package migrations

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
)

const (
	cutoverMigration     = "2026_12_08_090000_create_chord_workflow"
	cutoverBaselineCount = 14
)

func TestCutoverUpgradeBackupRestoreAndRepeatedMigration(t *testing.T) {
	conn, path := cutoverBaseline(t)
	ctx := conn.Context(t.Context())
	before := cutoverContent(t, conn)
	backup := filepath.Join(filepath.Dir(path), "before-upgrade.sqlite")
	if _, err := conn.Exec(ctx, "vacuum into ?", backup); err != nil {
		t.Fatal(err)
	}
	migrator := db.Migrator{DB: conn, Migrations: All}
	for _, want := range []int{len(All) - cutoverBaselineCount, 0, 0} {
		if ran, err := migrator.Migrate(ctx); err != nil || ran != want {
			t.Fatalf("upgrade ran %d, want %d: %v", ran, want, err)
		}
		if got := cutoverContent(t, conn); got != before {
			t.Fatal("upgrade changed existing catalogue, permissions or publication history")
		}
		cutoverIntegrity(t, conn, len(All))
	}
	if count, err := db.SelectOne[int](ctx, "select count(*) from users where can_submit_chords<>0"); err != nil || count != 0 {
		t.Fatalf("upgrade granted chord permissions: %d, %v", count, err)
	}
	for _, table := range []string{"raw_chords", "raw_chord_reviews", "chord_tasks", "chord_task_songs"} {
		if count, err := db.SelectOne[int](ctx, "select count(*) from "+table); err != nil || count != 0 {
			t.Fatalf("upgrade created operational work in %s: %d, %v", table, count, err)
		}
	}
	restored := cutoverOpen(t, backup)
	if got := cutoverContent(t, restored); got != before {
		t.Fatal("restored pre-upgrade backup differs from the baseline")
	}
	cutoverIntegrity(t, restored, cutoverBaselineCount)
	cutoverSchemaAbsent(t, restored)
	if ran, err := (db.Migrator{DB: restored, Migrations: All}).Migrate(t.Context()); err != nil || ran != len(All)-cutoverBaselineCount {
		t.Fatalf("restored backup could not upgrade: %d, %v", ran, err)
	}
	if got := cutoverContent(t, restored); got != before {
		t.Fatal("restored backup upgrade changed existing content")
	}
	cutoverIntegrity(t, restored, len(All))
}

func TestCutoverFailedMigrationRollsBackBeforeRetry(t *testing.T) {
	conn, _ := cutoverBaseline(t)
	before := cutoverContent(t, conn)
	failure := errors.New("synthetic failure after schema changes")
	failing := db.Migration{Name: cutoverMigration, Run: func(ctx context.Context) error {
		if err := createChordWorkflow(ctx); err != nil {
			return err
		}
		return failure
	}}
	if _, err := (db.Migrator{DB: conn, Migrations: []db.Migration{failing}}).Migrate(t.Context()); !errors.Is(err, failure) {
		t.Fatalf("expected injected migration failure, got %v", err)
	}
	cutoverIntegrity(t, conn, cutoverBaselineCount)
	cutoverSchemaAbsent(t, conn)
	if got := cutoverContent(t, conn); got != before {
		t.Fatal("failed migration changed existing content")
	}
	for _, want := range []int{len(All) - cutoverBaselineCount, 0} {
		if ran, err := (db.Migrator{DB: conn, Migrations: All}).Migrate(t.Context()); err != nil || ran != want {
			t.Fatalf("retry ran %d, want %d: %v", ran, want, err)
		}
	}
	cutoverIntegrity(t, conn, len(All))
}

func TestCutoverConcurrentMigrationsApplyOnce(t *testing.T) {
	first, path := cutoverBaseline(t)
	second := cutoverOpen(t, path)
	before := cutoverContent(t, first)
	var group sync.WaitGroup
	var ran [2]int
	var errs [2]error
	start := make(chan struct{})
	for i, conn := range []*db.DB{first, second} {
		group.Go(func() {
			<-start
			ran[i], errs[i] = (db.Migrator{DB: conn, Migrations: All}).Migrate(t.Context())
		})
	}
	close(start)
	group.Wait()
	if errs[0] != nil || errs[1] != nil || ran[0]+ran[1] != len(All)-cutoverBaselineCount {
		t.Fatalf("concurrent migration applied more than once or failed: %v, %v", ran, errs)
	}
	if got := cutoverContent(t, first); got != before {
		t.Fatal("concurrent upgrade changed existing content")
	}
	cutoverIntegrity(t, first, len(All))
}

func cutoverOpen(t *testing.T, path string) *db.DB {
	t.Helper()
	conn, err := db.Open(db.Config{URL: "sqlite:" + path}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func cutoverBaseline(t *testing.T) (*db.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "synthetic.sqlite")
	conn := cutoverOpen(t, path)
	before := migrationsBefore(cutoverMigration)
	if len(before) != cutoverBaselineCount {
		t.Fatalf("expected the reviewed %d-migration baseline, got %d", cutoverBaselineCount, len(before))
	}
	if ran, err := (db.Migrator{DB: conn, Migrations: before}).Migrate(t.Context()); err != nil || ran != cutoverBaselineCount {
		t.Fatalf("baseline migration failed: %d, %v", ran, err)
	}
	for _, query := range []string{
		"insert into artists(id,name,slug,created_at,updated_at) values(1,'Original fixture','original-fixture','2026-01-01','2026-01-01')",
		"insert into songs(id,artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,revision,created_at,updated_at) values(1,1,'Published fixture','published-fixture','C','Pop','Pemula','[C]Original words','Original','published',7,'2026-01-01','2026-01-01'),(2,1,'Private fixture','private-fixture','C','Pop','Pemula','[C]Original private words','Original','draft',3,'2026-01-01','2026-01-01')",
		"insert into users(id,name,email,password,is_admin,created_at,updated_at) values(1,'Original Admin','admin@example.invalid','untouched-hash',true,'2026-01-01','2026-01-01'),(2,'Original Reader','reader@example.invalid','other-hash',false,'2026-01-01','2026-01-01')",
		"update publication_settings set enabled=true,last_error='Existing evidence'",
		"insert into publication_days(day,planned_at,eligible,blocked) values('2026-12-07',1,50,3)",
		"insert into publication_slots(day,song_id,title,artist_name,slug,revision,content_hash,scheduled_at,status,published_at) values('2026-12-07',1,'Published fixture','Original fixture','published-fixture',6,'existing-hash',123,'published',456)",
	} {
		if _, err := conn.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	return conn, path
}

func cutoverContent(t *testing.T, conn *db.DB) [32]byte {
	t.Helper()
	var content [][][]any
	for _, query := range []string{
		"select id,name,slug,created_at,updated_at from artists order by id",
		"select id,artist_id,title,slug,chordpro,rights_note,status,revision,created_at,updated_at from songs order by id",
		"select id,name,email,password,is_admin,created_at,updated_at from users order by id",
		"select id,enabled,last_error from publication_settings order by id",
		"select day,planned_at,eligible,blocked from publication_days order by day",
		"select day,song_id,revision,content_hash,scheduled_at,status,published_at from publication_slots order by day,song_id",
	} {
		rows, err := conn.QueryContext(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		var table [][]any
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := rows.Scan(pointers...); err != nil {
				t.Fatal(err)
			}
			table = append(table, values)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
		content = append(content, table)
	}
	data, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(data)
}

func cutoverIntegrity(t *testing.T, conn *db.DB, migrations int) {
	t.Helper()
	ctx := conn.Context(t.Context())
	if result, err := db.SelectOne[string](ctx, "pragma integrity_check"); err != nil || result != "ok" {
		t.Fatalf("SQLite integrity check failed: %s, %v", result, err)
	}
	if count, err := db.SelectOne[int](ctx, "select count(*) from pragma_foreign_key_check"); err != nil || count != 0 {
		t.Fatalf("foreign-key violations: %d, %v", count, err)
	}
	if count, err := db.SelectOne[int](ctx, "select count(*) from migrations"); err != nil || count != migrations {
		t.Fatalf("migration count %d, want %d: %v", count, migrations, err)
	}
	if count, err := db.SelectOne[int](ctx, "select count(*)-count(distinct migration) from migrations"); err != nil || count != 0 {
		t.Fatalf("duplicate migration receipts: %d, %v", count, err)
	}
}

func cutoverSchemaAbsent(t *testing.T, conn *db.DB) {
	t.Helper()
	ctx := conn.Context(t.Context())
	if count, err := db.SelectOne[int](ctx, "select count(*) from sqlite_master where name in ('raw_chords','raw_chord_reviews','chord_tasks','chord_task_songs','chord_workflow_lock')"); err != nil || count != 0 {
		t.Fatalf("unexpected workflow schema: %d, %v", count, err)
	}
	if count, err := db.SelectOne[int](ctx, "select count(*) from pragma_table_info('users') where name='can_submit_chords'"); err != nil || count != 0 {
		t.Fatalf("unexpected workflow permission column: %d, %v", count, err)
	}
}
