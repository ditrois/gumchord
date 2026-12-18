package commands

import (
	"app/actions"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"io"
	"os"
)

type ImportSpotifyChartTotals struct{}

func (*ImportSpotifyChartTotals) Name() string { return "spotify:chart-totals:import" }
func (*ImportSpotifyChartTotals) Description() string {
	return "Import a timestamped Kworb Spotify Indonesia lifetime-totals CSV snapshot"
}
func (*ImportSpotifyChartTotals) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "FILE", Description: "Private validated Kworb CSV snapshot", Required: true},
		{Name: "CAPTURED_AT", Description: "UTC RFC3339 snapshot time", Required: true},
	}
}
func (*ImportSpotifyChartTotals) Run(ctx context.Context, c *console.Console) error {
	f, err := os.Open(c.Args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	const maxCSV = 4 << 20
	if !info.Mode().IsRegular() || info.Size() > maxCSV {
		return fmt.Errorf("expected a regular private CSV file no larger than 4 MiB")
	}
	content, err := io.ReadAll(io.LimitReader(f, maxCSV+1))
	if err != nil {
		return err
	}
	if len(content) > maxCSV {
		return fmt.Errorf("CSV exceeds 4 MiB")
	}
	result, err := actions.ImportKworbIndonesiaSpotifyTotals(ctx, bytes.NewReader(content), c.Args[1])
	if err != nil {
		return err
	}
	c.Successf("Imported %d of %d rows at %s; %d title-less rows held for review.",
		result.Imported, result.Rows, result.CapturedAt, result.NeedsReview)
	return nil
}

var _ laravel.Command = (*ImportSpotifyChartTotals)(nil)

type SyncSpotifyChartTotals struct{}

func (*SyncSpotifyChartTotals) Name() string { return "spotify:chart-totals:sync" }
func (*SyncSpotifyChartTotals) Description() string {
	return "Fetch and store one validated Kworb Spotify Indonesia lifetime-totals snapshot"
}
func (*SyncSpotifyChartTotals) Run(ctx context.Context, c *console.Console) error {
	result, err := actions.FetchKworbIndonesiaSpotifyTotals(ctx)
	if err != nil {
		return err
	}
	c.Successf("Stored %d Spotify Indonesia rows at %s from one Kworb request.",
		result.Imported, result.CapturedAt)
	return nil
}

var _ laravel.Command = (*SyncSpotifyChartTotals)(nil)

type SurveySpotifyChordReferences struct {
	offset, limit int
}

func (*SurveySpotifyChordReferences) Name() string { return "chord-references:spotify-survey" }
func (*SurveySpotifyChordReferences) Description() string {
	return "Rank missing-chord drafts by verified Spotify Indonesia charted streams"
}
func (cmd *SurveySpotifyChordReferences) Flags(f *flag.FlagSet) {
	f.IntVar(&cmd.offset, "offset", 0, "Skip this many candidates in ranked order")
	f.IntVar(&cmd.limit, "limit", 50, "Return 1–200 candidates")
}
func (cmd *SurveySpotifyChordReferences) Run(ctx context.Context, c *console.Console) error {
	survey, err := actions.SurveySpotifyChordResearch(ctx, cmd.offset, cmd.limit)
	if err != nil {
		return err
	}
	content, err := json.Marshal(survey)
	if err != nil {
		return err
	}
	c.Line(string(content))
	return nil
}

var _ laravel.Command = (*SurveySpotifyChordReferences)(nil)
