package migrations

import (
	"context"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
)

func TestContentDatesUpgradeDoesNotInventHistoricalDates(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Migrations: migrationsBefore("2026_12_08_070000_create_song_content_dates")}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + t.TempDir() + "/upgrade.sqlite"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	artist, err := db.Exec(ctx, "insert into artists(name,slug,created_at,updated_at)values('Original Artist','original-artist','2020-01-01','2026-12-01')")
	if err != nil {
		t.Fatal(err)
	}
	artistID, err := artist.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	result, err := db.Exec(ctx, "insert into songs(artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,revision,created_at,updated_at)values(?,'Original Song','original-song','C','Pop','Pemula','[C]Original fixture','Original','published',7,'2020-01-01','2026-12-01')", artistID)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(ctx, func(ctx context.Context) error { return createSongContentDates(ctx) }); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("song_content_dates", 0)
	c.AssertDatabaseHas("songs", db.Values{"id": id, "slug": "original-song", "status": "published", "revision": 7, "created_at": "2020-01-01", "updated_at": "2026-12-01", "chordpro": "[C]Original fixture"})
}
