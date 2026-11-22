package experiment

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Modes lists the comparisons of two outputs that Equal knows.
var Modes = []string{"stdout", "exit", "json-set", "lines-set"}

// Equal returns the comparison of two stdout payloads for mode: byte equality, no check at all (exit), equal JSON values with arrays as unordered collections, or equal sets of non-empty lines.
func Equal(mode string) (func(a, b []byte) bool, error) {
	switch mode {
	case "stdout":
		return bytes.Equal, nil
	case "exit":
		return func(_, _ []byte) bool { return true }, nil
	case "json-set":
		return jsonSetEqual, nil
	case "lines-set":
		return func(a, b []byte) bool { return slices.Equal(lineSet(a), lineSet(b)) }, nil
	}
	return nil, fmt.Errorf("compare %q is not one of %v", mode, Modes)
}

func lineSet(b []byte) []string {
	var lines []string
	for l := range strings.SplitSeq(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	slices.Sort(lines)
	return slices.Compact(lines)
}

func jsonSetEqual(a, b []byte) bool {
	ca, okA := canonical(a)
	cb, okB := canonical(b)
	return okA && okB && ca == cb
}

func canonical(raw []byte) (string, bool) {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return "", false
	}
	return normalise(v), true
}

func normalise(v any) string {
	switch x := v.(type) {
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = normalise(e)
		}
		slices.Sort(parts)
		return "[" + strings.Join(parts, ",") + "]"
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			kb, _ := json.Marshal(k)
			parts[i] = string(kb) + ":" + normalise(x[k])
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}
