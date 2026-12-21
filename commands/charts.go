package commands

import (
	"app/actions"
	"app/services"
	"app/support/charts"
	"context"
	"fmt"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/schedule"
	"io"
	"net/http"
	"time"
)

type SyncCharts struct{}

func (*SyncCharts) Name() string { return "charts:sync" }
func (*SyncCharts) Description() string {
	return "Refresh the top 100 Spotify Indonesia chart from Kworb"
}
func (*SyncCharts) Run(ctx context.Context, c *console.Console) error {
	if err := syncCharts(ctx); err != nil {
		return err
	}
	c.Successf("Updated 100 chart entries.")
	return nil
}

var _ laravel.Command = (*SyncCharts)(nil)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("kworb-indonesia", syncCharts).WeeklyOn(time.Monday, "01:00")
	s.Call("chord-workflow-tasks", actions.SyncChordTasks).EveryFiveMinutes()
}
func syncCharts(ctx context.Context) error {
	guarded, release, lockErr := services.From(ctx).Writers.Acquire(ctx)
	if lockErr != nil {
		return lockErr
	}
	defer release()
	ctx = guarded

	req, err := http.NewRequestWithContext(ctx, "GET", charts.Source, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "GumChord/1.0 (+https://gumchord.com)")
	response, err := services.From(ctx).HTTP.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return fmt.Errorf("Kworb returned %d", response.StatusCode)
	}
	entries, err := charts.Parse(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return err
	}
	return actions.ReplaceChart(ctx, entries)
}
