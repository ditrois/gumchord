package migrations

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"testing"
)

func TestSongResearchUpgradePreservesExistingContentAndReference(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Migrations: migrationsBefore("2026_12_08_080000_add_song_research_notes")}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + t.TempDir() + "/upgrade.sqlite"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	if _, err := db.Exec(ctx, "insert into artists(id,name,slug,created_at,updated_at) values(1,'Original Artist','original-artist','2026-01-01','2026-01-01')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "insert into songs(id,artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,playing_notes,chord_reference_url,revision,created_at,updated_at) values(1,1,'Original Song','original-song','C','Pop','Pemula','[C]Original fixture','Original','draft','Existing public practice notes','https://example.com/original-reference',3,'2026-01-01','2026-01-01')"); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(ctx, addSongResearchNotes); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("songs", db.Values{"id": 1, "title": "Original Song", "chordpro": "[C]Original fixture", "playing_notes": "Existing public practice notes", "status": "draft", "revision": 3, "chord_reference_url": "https://example.com/original-reference", "research_notes": ""})
}
