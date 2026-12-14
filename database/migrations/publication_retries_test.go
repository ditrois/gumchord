package migrations

import (
	"context"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"testing"
)

func TestPublicationRetryUpgradePreservesHistoryConstraintsAndSequence(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Migrations: migrationsBefore("2026_12_14_000000_add_publication_retries")}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + t.TempDir() + "/retry-upgrade.sqlite"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	for _, q := range []string{
		"insert into artists(id,name,slug,created_at,updated_at) values(1,'Original','original','2026-01-01','2026-01-01')",
		"insert into songs(id,artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,revision,created_at,updated_at) values(1,1,'Original','original','C','Pop','Pemula','[C]Original fixture','Original','ready',7,'2026-01-01','2026-01-01')",
		"insert into publication_days(day,planned_at,eligible,blocked,target) values('2026-12-14',1,20,3,15)",
		"insert into publication_slots(id,day,song_id,title,artist_name,slug,revision,content_hash,scheduled_at,status,reason,pool) values(11,'2026-12-14',1,'Original','Original','original',6,'original-hash',123,'skipped','Keep this evidence','manual')",
		"insert into publication_slots(id,day,title,artist_name,slug,revision,content_hash,scheduled_at,status) values(99,'2026-12-14','Removed','Original','removed',1,'removed-hash',124,'expired')",
		"delete from publication_slots where id=99",
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Transaction(ctx, addPublicationRetries); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("publication_slots", db.Values{"id": 11, "song_id": 1, "status": "skipped", "scheduled_at": 123, "content_hash": "original-hash", "reason": "Keep this evidence", "pool": "manual"})
	c.AssertDatabaseHas("publication_days", db.Values{"day": "2026-12-14", "target": 15, "planned_at": 1})
	insert := func(ctx context.Context) error {
		_, err := db.Exec(ctx, "insert into publication_slots(day,song_id,title,artist_name,slug,revision,content_hash,scheduled_at,retry_of)values('2026-12-14',1,'Original','Original','original',7,'new-hash',1000,11)")
		return err
	}
	if err := insert(ctx); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("publication_slots", db.Values{"id": 100, "status": "pending", "retry_of": 11})
	if err := insert(ctx); db.FailureOf(err) != db.UniqueViolation {
		t.Fatalf("duplicate pending retry accepted: %v", err)
	}
	if _, err := db.Exec(ctx, "update publication_slots set status='invalid' where id=100"); err == nil {
		t.Fatal("invalid status accepted")
	}
	violations, err := db.Select[struct{ Table string }](ctx, "pragma foreign_key_check")
	if err != nil || len(violations) != 0 {
		t.Fatalf("broken retry foreign keys: %v %v", violations, err)
	}
	if _, err := db.Exec(ctx, "update publication_slots set retry_of=999 where id=100"); db.FailureOf(err) != db.ForeignKeyViolation {
		t.Fatalf("invalid retry reference accepted: %v", err)
	}
}
