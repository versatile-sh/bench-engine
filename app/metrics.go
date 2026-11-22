package app

import (
	"os"

	"github.com/versatile-sh/bench-engine/core/metrics"
	"github.com/versatile-sh/bench-engine/schema"
)

func (m measureFlags) exportMetrics(rows []schema.Row) error {
	if m.metrics == "" {
		return nil
	}
	return os.WriteFile(m.metrics, []byte(metrics.Render(rows)), 0o600)
}
