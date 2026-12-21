package migrations

import (
	"app/models"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
)

func TestSongGuidanceBackfillsOnlyMatchingPilotCharts(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Migrations: migrationsBefore("2026_12_23_000000_add_song_guidance")}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + t.TempDir() + "/upgrade.sqlite"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	if _, err := db.Exec(ctx, "insert into artists(id,name,slug,created_at,updated_at) values(1,'Original Artist','original-artist','2026-01-01','2026-01-01')"); err != nil {
		t.Fatal(err)
	}
	for _, song := range []struct{ slug, key, source string }{
		{"bagus-wirata-batur-kintamani", "E", ""},
		{"mahalini-buru-buru", "C", "https://www.youtube.com/watch?v=SydRcrZ166A"},
		{"unrelated-song", "E", "https://www.youtube.com/watch?v=SydRcrZ166A"},
	} {
		if _, err := db.Exec(ctx, "insert into songs(artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,source_url,revision,created_at,updated_at) values(1,'Original fixture',?,?,'Pop','Pemula','[E]Test','Original','published',?,7,'2026-01-01','2026-01-01')",
			song.slug, song.key, song.source); err != nil {
			t.Fatal(err)
		}
	}
	before, err := models.SongContentHashes(ctx, []int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "insert into song_content_dates (song_id,content_hash,modified_at) values(1,?,?)", before[1].Exact, "2026-12-22T12:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(ctx, addSongGuidance); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("songs", db.Values{"slug": "bagus-wirata-batur-kintamani", "alternate_capo": 4, "revision": 7})
	c.AssertDatabaseHas("songs", db.Values{"slug": "mahalini-buru-buru", "listening_start": 169, "revision": 7})
	c.AssertDatabaseHas("songs", db.Values{"slug": "unrelated-song", "listening_url": "", "revision": 7})
	after, err := models.SongContentHashes(ctx, []int64{1})
	if err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("song_content_dates", db.Values{"song_id": 1, "content_hash": after[1].Exact, "modified_at": "2026-12-22T12:00:00Z"})
}
