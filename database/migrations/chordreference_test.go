package migrations

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"testing"
)

func TestChordReferenceUpgradePreservesExistingSongs(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Migrations: migrationsBefore("2026_12_08_060000_add_chord_reference_url")}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + t.TempDir() + "/upgrade.sqlite"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	_, err := db.Exec(ctx, "insert into artists(id,name,slug,created_at,updated_at) values(1,'Original Artist','original-artist','2026-01-01','2026-01-01')")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, "insert into songs(id,artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,source_url,youtube_url,revision,created_at,updated_at) values(1,1,'Original Song','original-song','C','Pop','Pemula','[C]Original fixture','Original','draft','https://example.com/release','https://www.youtube.com/watch?v=aqz-KE-bpKQ',3,'2026-01-01','2026-01-01')")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(ctx, addChordReferenceURL); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("songs", db.Values{"id": 1, "artist_id": 1, "slug": "original-song", "chordpro": "[C]Original fixture", "source_url": "https://example.com/release", "youtube_url": "https://www.youtube.com/watch?v=aqz-KE-bpKQ", "status": "draft", "revision": 3, "chord_reference_url": ""})
}
