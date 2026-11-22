package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/versatile-sh/bench-engine/core/policy"
	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/suite"
)

func loadPolicies(env Env, suitePath string, flags []string) (map[string]policy.Policy, error) {
	specs := map[string]string{}
	if suitePath != "" {
		raw, err := os.ReadFile(suitePath)
		if err != nil {
			return nil, err
		}
		s, err := suite.Parse(raw, filepath.Dir(suitePath), env.Lookup)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", suitePath, err)
		}
		specs = s.Policies
	}
	for _, f := range flags {
		metric, spec, ok := strings.Cut(f, "=")
		if !ok {
			return nil, fmt.Errorf("-policy %q is not metric=spec", f)
		}
		specs[metric] = spec
	}
	out := map[string]policy.Policy{}
	for metric, spec := range specs {
		m, err := sample.Select(metric)
		if err != nil || len(m) != 1 {
			return nil, fmt.Errorf("policy for %q: want one metric name", metric)
		}
		p, err := policy.Parse(spec)
		if err != nil {
			return nil, fmt.Errorf("policy for %s: %w", metric, err)
		}
		out[m[0].Name] = p
	}
	return out, nil
}
