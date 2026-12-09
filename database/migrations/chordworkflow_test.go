package migrations

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"testing"
)

func TestChordWorkflowUpgradePreservesCatalogueUsersAndPublicationHistory(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Migrations: migrationsBefore("2026_12_08_090000_create_chord_workflow")}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + t.TempDir() + "/upgrade.sqlite"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	for _, q := range []string{
		"insert into artists(id,name,slug,created_at,updated_at) values(1,'Original','original','2026-01-01','2026-01-01')",
		"insert into songs(id,artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,revision,created_at,updated_at) values(1,1,'Original song','original-song','C','Pop','Pemula','[C]Original fixture','Original','published',7,'2026-01-01','2026-01-01')",
		"insert into users(id,name,email,password,is_admin,created_at,updated_at) values(1,'Existing Admin','test@example.invalid','untouched-hash',true,'2026-01-01','2026-01-01')",
		"update publication_settings set enabled=true,last_error='Existing evidence'",
		"insert into publication_days(day,planned_at,eligible,blocked) values('2026-12-07',1,50,3)",
		"insert into publication_slots(day,song_id,title,artist_name,slug,revision,content_hash,scheduled_at,status,published_at) values('2026-12-07',1,'Original song','Original','original-song',6,'existing-hash',123,'published',456)",
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Transaction(ctx, createChordWorkflow); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("songs", db.Values{"id": 1, "status": "published", "revision": 7, "chordpro": "[C]Original fixture"})
	c.AssertDatabaseHas("users", db.Values{"id": 1, "is_admin": true, "can_submit_chords": false, "password": "untouched-hash"})
	c.AssertDatabaseHas("publication_settings", db.Values{"enabled": true, "last_error": "Existing evidence"})
	c.AssertDatabaseHas("publication_days", db.Values{"day": "2026-12-07", "eligible": 50, "target": 0})
	c.AssertDatabaseHas("publication_slots", db.Values{"song_id": 1, "content_hash": "existing-hash", "status": "published", "scheduled_at": 123, "published_at": 456, "pool": "legacy"})
	c.AssertDatabaseCount("raw_chords", 0)
	c.AssertDatabaseCount("chord_tasks", 0)
}
