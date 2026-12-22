package migrations

import (
	"context"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

var All = []db.Migration{
	{Name: "2026_12_06_000000_create_catalogue", Run: createCatalogue},
	{Name: "2026_12_06_010000_create_admin", Run: createAdmin},
	{Name: "2026_12_07_000000_add_editorial_fields", Run: addEditorialFields},
	{Name: "2026_12_07_010000_create_reports", Run: createReports},
	{Name: "2026_12_07_020000_add_language", Run: addLanguage},
	{Name: "2026_12_07_030000_create_community", Run: createCommunity},
	{Name: "2026_12_07_040000_add_song_backlog", Run: addSongBacklog},
	{Name: "2026_12_07_050000_create_youtube_snapshots", Run: createYouTubeSnapshots},
	{Name: "2026_12_08_030000_create_trending_songs", Run: createTrendingSongs},
	{Name: "2026_12_08_040000_create_publications", Run: createPublications},
	{Name: "2026_12_08_050000_add_artist_credits", Run: addArtistCredits},
	{Name: "2026_12_08_060000_add_chord_reference_url", Run: addChordReferenceURL},
	{Name: "2026_12_08_070000_create_song_content_dates", Run: createSongContentDates},
	{Name: "2026_12_08_080000_add_song_research_notes", Run: addSongResearchNotes},
	{Name: "2026_12_08_090000_create_chord_workflow", Run: createChordWorkflow},
	{Name: "2026_12_14_000000_add_publication_retries", Run: addPublicationRetries},
	{Name: "2026_12_18_000000_create_song_search", Run: createSongSearch},
	{Name: "2026_12_18_010000_create_song_search_words", Run: createSongSearchWords},
	{Name: "2026_12_18_020000_create_spotify_chart_total_snapshots", Run: createSpotifyChartTotalSnapshots},
	{Name: "2026_12_22_050000_create_chord_task_dismissals", Run: createChordTaskDismissals},
	{Name: "2026_12_23_000000_add_song_guidance", Run: addSongGuidance},
	{Name: "2026_12_24_000000_create_song_practice_links", Run: createSongPracticeLinks},
}

func createCatalogue(ctx context.Context) error {
	if err := schema.Create(ctx, "artists", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.String("slug").Unique()
		t.Timestamps()
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "songs", func(t *schema.Blueprint) {
		t.ID()
		t.ForeignID("artist_id").Constrained().CascadeOnDelete()
		t.String("title")
		t.String("slug").Unique()
		t.String("musical_key")
		t.String("genre")
		t.String("difficulty")
		t.Text("chordpro")
		t.Text("rights_note")
		t.String("status")
		t.Boolean("featured").Default(false)
		t.Timestamps()
		t.Index("status", "id")
		t.Index("artist_id", "status")
	})
}
