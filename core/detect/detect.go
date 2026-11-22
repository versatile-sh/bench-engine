// Package detect turns a table of (item, tool, detected) into recall with Wilson intervals and pairwise McNemar tests.
package detect

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/bench-engine/core/stats"
)

// Recall is the share of items a tool detected, with its 95% Wilson interval.
type Recall struct {
	Tool     string  `json:"tool"`
	Items    int     `json:"items"`
	Detected int     `json:"detected"`
	Recall   float64 `json:"recall"`
	Lo       float64 `json:"ci95_lo"`
	Hi       float64 `json:"ci95_hi"`
}

// Pair is McNemar's test of two tools over the items both saw.
type Pair struct {
	A       string              `json:"a"`
	B       string              `json:"b"`
	OnlyA   int                 `json:"only_a"`
	OnlyB   int                 `json:"only_b"`
	McNemar stats.McNemarResult `json:"mcnemar"`
}

// Report holds every tool's recall and every pair of tools.
type Report struct {
	Tools []Recall `json:"tools"`
	Pairs []Pair   `json:"pairs"`
}

// Analyze reads CSV records item,tool,detected (a header row is skipped) and computes the report.
func Analyze(r io.Reader) (Report, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = 3
	cr.TrimLeadingSpace = true
	var order []string
	seen := map[string]map[string]bool{}
	for line := 1; ; line++ {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Report{}, err
		}
		item, tool := strings.TrimSpace(rec[0]), strings.TrimSpace(rec[1])
		hit, err := strconv.ParseBool(strings.TrimSpace(rec[2]))
		if err != nil {
			if line == 1 {
				continue
			}
			return Report{}, fmt.Errorf("record %d: detected %q is not a boolean", line, rec[2])
		}
		if item == "" || tool == "" {
			return Report{}, fmt.Errorf("record %d: empty item or tool", line)
		}
		if seen[tool] == nil {
			seen[tool] = map[string]bool{}
			order = append(order, tool)
		}
		if _, dup := seen[tool][item]; dup {
			return Report{}, fmt.Errorf("record %d: %s already has a result for %s", line, tool, item)
		}
		seen[tool][item] = hit
	}
	if len(order) == 0 {
		return Report{}, errors.New("no records")
	}
	var rep Report
	for _, tool := range order {
		k := 0
		for _, hit := range seen[tool] {
			if hit {
				k++
			}
		}
		n := len(seen[tool])
		lo, hi := stats.Wilson(k, n, stats.Z95)
		rep.Tools = append(rep.Tools, Recall{Tool: tool, Items: n, Detected: k, Recall: float64(k) / float64(n), Lo: lo, Hi: hi})
	}
	for i, a := range order {
		for _, b := range order[i+1:] {
			var onlyA, onlyB int
			items := make([]string, 0, len(seen[a]))
			for item := range seen[a] {
				items = append(items, item)
			}
			slices.Sort(items)
			for _, item := range items {
				hb, ok := seen[b][item]
				if !ok {
					continue
				}
				switch ha := seen[a][item]; {
				case ha && !hb:
					onlyA++
				case hb && !ha:
					onlyB++
				}
			}
			rep.Pairs = append(rep.Pairs, Pair{A: a, B: b, OnlyA: onlyA, OnlyB: onlyB, McNemar: stats.McNemar(onlyA, onlyB)})
		}
	}
	return rep, nil
}
