package migrations

import (
	"testing"

	"app/models"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
)

func TestSongSearchMigrationBackfillsOnlyPublishedSongs(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrationsBefore("2026_12_18_000000_create_song_search"),
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + t.TempDir() + "/upgrade.sqlite"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	for _, query := range []string{
		`insert into artists(id,name,slug,aliases) values
			(1,'Original Artist','original-artist','Harmoni Lama'),
			(2,'Guest Artist','guest-artist','Sinar Pagi')`,
		`insert into songs(id,artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,revision)
			values (1,1,'Lentera Malam','lentera-malam','C','Pop','Pemula','[C]Original verse','Original','published',5),
				(2,1,'Lentera Pribadi','lentera-pribadi','C','Pop','Pemula','[C]Original verse','Original','draft',1),
				(3,1,'Lentera Senja','lentera-senja','C','Pop','Pemula','[C]Original verse','Original','ready',1)`,
		`insert into song_collaborators(song_id,artist_id,position) values (1,2,1)`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Transaction(ctx, createSongSearch); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("song_search", 1)
	if err := db.Transaction(ctx, createSongSearchWords); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("song_search_words", 1)
	c.AssertDatabaseHas("songs", db.Values{"id": 1, "status": "published", "title": "Lentera Malam", "revision": 5, "chordpro": "[C]Original verse"})
	for _, query := range []string{"ntera", "l Artist, Guest", "moni La", "nar Pa", "Guest Lentera"} {
		rows, total, err := models.Songs(ctx, models.Filters{Query: query})
		if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != 1 {
			t.Fatalf("search substring %q after backfill: %d rows, count %d, error %v", query, len(rows), total, err)
		}
	}
}
