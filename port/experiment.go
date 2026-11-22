package port

import (
	"context"

	"github.com/versatile-sh/bench-engine/schema"
)

// Publisher receives every trial an experiment ran; its errors never reach the experiment's caller.
type Publisher interface {
	Publish(ctx context.Context, t schema.Trial) error
}
