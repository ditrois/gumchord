package feature_test

import (
	"app/actions"
	"fmt"
	"go.laravel.com/db"
	"testing"
)

func TestSpotifySurveyRanksStreamsAndPaginatesWithoutChangingSongs(t *testing.T) {
	c, _, ids := rawQueueFixture(t, 4)
	ctx := c.Context()
	for i, streams := range []int{900, 100, 80} {
		_, err := db.Exec(ctx, `insert into spotify_chart_total_snapshots
		(country,spotify_track_id,captured_at,source_url,source_rank,artist,title,days,peak_rank,total_charted_streams,spotify_track_url,artist_source_url)
		values('id',?,'2026-12-18T00:00:00Z','https://kworb.net/spotify/country/id_daily_totals.html',?,'Original Test Artist',?,1,1,?,'https://kworb.net/spotify/track/fixture.html','https://kworb.net/spotify/artist/fixture.html')`, fmt.Sprintf("%022d", i), i+1, fmt.Sprintf("Original queue %02d", min(i, 1)), streams)
		if err != nil {
			t.Fatal(err)
		}
	}
	survey, err := actions.SurveySpotifyChordResearch(ctx, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if survey.Matched != 2 || survey.Unmatched != 2 || len(survey.Candidates) != 2 || survey.Candidates[0].ID != ids[0] || survey.Candidates[1].ID != ids[1] || survey.Candidates[1].SpotifyMatchCount != 2 {
		t.Fatalf("unexpected stream ranking: %+v", survey)
	}
	page, err := actions.SurveySpotifyChordResearch(ctx, 1, 1)
	if err != nil || len(page.Candidates) != 1 || page.Candidates[0].ID != ids[1] {
		t.Fatalf("pagination: %+v %v", page, err)
	}
	c.Command("chord-references:spotify-survey --limit=1 --offset=1").AssertSuccessful().AssertOutputContains(`"spotify_charted_streams":100`)
	for _, id := range ids {
		c.AssertDatabaseHas("songs", db.Values{"id": id, "status": "draft", "revision": 1, "chordpro": "", "chord_reference_url": ""})
	}
	c.AssertDatabaseCount("raw_chords", 0)
}
