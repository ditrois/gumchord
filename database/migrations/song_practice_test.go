package migrations

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
)

func TestPracticeLinkUpgradeSeedsOnlyPublishedPilotPairs(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Migrations: migrationsBefore("2026_12_24_000000_create_song_practice_links")}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + t.TempDir() + "/upgrade.sqlite"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	if _, err := db.Exec(ctx, "insert into artists(id,name,slug) values(1,'Original Artist','original-artist')"); err != nil {
		t.Fatal(err)
	}
	for i, slug := range []string{"mahalini-buru-buru", "bagus-wirata-batur-kintamani", "rocktober-firasat", "aa-raka-sidan-kuangan-bayuhan", "dek-ulik-de-kija-kija"} {
		status := "published"
		if i == 4 {
			status = "ready"
		}
		if _, err := db.Exec(ctx, "insert into songs(id,artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status) values(?,1,'Original fixture',?,'C','Pop','Pemula','[C]Original','Original',?)", i+1, slug, status); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Transaction(ctx, createSongPracticeLinks); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("song_practice_links", 3)
	c.AssertDatabaseHas("song_practice_links", db.Values{"song_id": 1, "target_song_id": 2, "position": 1})
	c.AssertDatabaseHas("song_practice_links", db.Values{"song_id": 2, "target_song_id": 4, "position": 1})
	c.AssertDatabaseHas("song_practice_links", db.Values{"song_id": 2, "target_song_id": 3, "position": 2})
	c.AssertDatabaseMissing("song_practice_links", db.Values{"song_id": 3, "target_song_id": 5})
}
