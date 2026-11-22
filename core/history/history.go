// Package history validates, encodes and selects the rows of an append-only benchmark history in JSON lines.
package history

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/bench-engine/schema"
)

var sources = []string{"bench run", "bench compare", "bench bisect", "bench experiment", "backfill"}

// Validate reports why a row may not enter the history: a missing identity field, an unknown mode or source, a bad date, an inverted interval or missing samples.
func Validate(r schema.Row) error {
	if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
		return fmt.Errorf("date %q is not an ISO day", r.Date)
	}
	for name, v := range map[string]string{"run_id": r.RunID, "session": r.Session, "tool": r.Tool, "target": r.Target} {
		if v == "" {
			return fmt.Errorf("%s is empty", name)
		}
	}
	if r.Mode != "warm" && r.Mode != "cold" {
		return fmt.Errorf("mode %q is neither warm nor cold", r.Mode)
	}
	if !slices.Contains(sources, r.Source) {
		return fmt.Errorf("source %q is not one of %v", r.Source, sources)
	}
	if r.Runs < 1 || len(r.WallS) != r.Runs {
		return fmt.Errorf("runs %d does not match %d wall samples", r.Runs, len(r.WallS))
	}
	if r.CI95[0] > r.CI95[1] || (r.RatioCI95 != nil && r.RatioCI95[0] > r.RatioCI95[1]) {
		return errors.New("an interval is inverted")
	}
	if r.Ratio != 0 && r.BaselineTool == "" {
		return errors.New("ratio without baseline_tool")
	}
	return nil
}

// Encode validates rows and renders them as JSON lines; it fails, producing nothing, when a row is invalid.
func Encode(rows ...schema.Row) ([]byte, error) {
	var buf bytes.Buffer
	for i, r := range rows {
		if err := Validate(r); err != nil {
			return nil, fmt.Errorf("history row %d: %w", i, err)
		}
		line, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

// Decode reads JSON lines, skipping blank lines, and names the line of the first malformed row.
func Decode(r io.Reader) ([]schema.Row, error) {
	var rows []schema.Row
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 64<<20)
	for n := 1; sc.Scan(); n++ {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		var row schema.Row
		if err := json.Unmarshal(sc.Bytes(), &row); err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		rows = append(rows, row)
	}
	return rows, sc.Err()
}

// Match reports whether a row belongs to a session id, a run id or a commit (a prefix of at least seven characters counts).
func Match(r schema.Row, selector string) bool {
	if selector == "" {
		return false
	}
	return r.Session == selector || r.RunID == selector || r.Commit == selector || (len(selector) >= 7 && strings.HasPrefix(r.Commit, selector))
}

// Key identifies what a row measured: tool, target, mode and CPU set.
func Key(r schema.Row) string {
	return strings.Join([]string{r.Tool, r.Target, r.Mode, r.CPUs}, "|")
}

// Latest keeps, for each key, the last row matching the selector; the order of first appearance is kept.
func Latest(rows []schema.Row, selector string) []schema.Row {
	var out []schema.Row
	at := map[string]int{}
	for _, r := range rows {
		if !Match(r, selector) {
			continue
		}
		k := Key(r)
		if i, ok := at[k]; ok {
			out[i] = r
			continue
		}
		at[k] = len(out)
		out = append(out, r)
	}
	return out
}

// Before returns the rows of one key that precede the last row matching the selector, oldest first: the history a policy compares it with.
func Before(rows []schema.Row, key, selector string) []schema.Row {
	end := -1
	for i, r := range rows {
		if Match(r, selector) && Key(r) == key {
			end = i
		}
	}
	var out []schema.Row
	for _, r := range rows[:max(end, 0)] {
		if Key(r) == key && !Match(r, selector) {
			out = append(out, r)
		}
	}
	return out
}

// Round4 rounds to four decimals so history lines stay short and stable.
func Round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// NewRunID returns a sortable identifier for one invocation: the UTC second and four random bytes.
func NewRunID(now time.Time) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return now.UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b[:])
}
