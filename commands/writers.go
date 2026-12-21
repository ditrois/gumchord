package commands

import (
	"app/services"
	"app/support/writers"
	"context"
	"go.laravel.com/console"
)

type CheckWriters struct{}

func (*CheckWriters) Name() string { return "writer:check" }
func (*CheckWriters) Description() string {
	return "Check the configured production writer mutex without changing application data"
}
func (*CheckWriters) Run(ctx context.Context, c *console.Console) error {
	g := &services.From(ctx).Writers
	if g.Path == "" {
		return writers.ErrUnavailable
	}
	_, release, err := g.Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	c.Line("writer coordination verified")
	return nil
}
