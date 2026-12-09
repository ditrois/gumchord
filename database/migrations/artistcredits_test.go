package migrations

import (
	"context"
	"fmt"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"testing"
)

func TestArtistCreditUpgradePreservesSongsAndReusesProfiles(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Migrations: migrationsBefore("2026_12_08_050000_add_artist_credits")}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + t.TempDir() + "/upgrade.sqlite"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	names := [][2]string{{"eńau, Ari Lesmana", "enau-ari-lesmana"}, {"Gloria Jessica, Ade Govinda", "gloria-jessica-ade-govinda"}, {"Kahitna, Monita Tahalea", "kahitna-monita-tahalea"}, {"Virgoun, Audy", "virgoun-audy"}, {"Lealona, The Jeblogs", "lealona-the-jeblogs"}, {"For Revenge, Stereo Wall", "for-revenge-stereo-wall"}, {"Fourtwnty, Charita Utami", "fourtwnty-charita-utami"}, {"Andra & The Backbone", "andra-the-backbone"}, {"Joni Agung & Double T", "joni-agung-double-t"}, {"Kahitna", "kahitna"}}
	for i, n := range names {
		if _, err := db.Exec(ctx, "insert into artists(id,name,slug,created_at,updated_at)values(?,?,?,'2026-01-01','2026-01-01')", i+1, n[0], n[1]); err != nil {
			t.Fatal(err)
		}
		status := []string{"published", "ready", "draft"}[i%3]
		if _, err := db.Exec(ctx, "insert into songs(id,artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,revision,created_at,updated_at)values(?,?,?,?,'C','Pop','Pemula','[C]Original fixture','Original',?,4,'2026-01-01','2026-01-01')", i+1, i+1, n[0], fmt.Sprintf("fixture-%d", i), status); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Transaction(ctx, addArtistCredits); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("artists", 23)
	c.AssertDatabaseCount("artist_redirects", 7)
	c.AssertDatabaseCount("song_collaborators", 7)
	c.AssertDatabaseHas("songs", db.Values{"id": 3, "artist_id": 10, "revision": 5, "chordpro": "[C]Original fixture", "status": "draft", "slug": "fixture-2"})
	for i := range names {
		rev := 4
		if i < 7 {
			rev = 5
		}
		c.AssertDatabaseHas("songs", db.Values{"id": i + 1, "revision": rev, "status": []string{"published", "ready", "draft"}[i%3], "chordpro": "[C]Original fixture"})
		c.AssertDatabaseHas("artists", db.Values{"id": i + 1, "name": names[i][0]})
	}
	if err := db.Transaction(ctx, backfillArtistCredits); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("song_collaborators", 7)
	c.AssertDatabaseHas("songs", db.Values{"id": 1, "revision": 5})
}

func TestArtistCreditUpgradeSlugCollisionRollsBack(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Migrations: migrationsBefore("2026_12_08_050000_add_artist_credits")}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + t.TempDir() + "/collision.sqlite"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	for _, n := range [][2]string{{"eńau, Ari Lesmana", "enau-ari-lesmana"}, {"Different Person", "enau"}} {
		if _, err := db.Exec(ctx, "insert into artists(name,slug,created_at,updated_at)values(?,?,'2026-01-01','2026-01-01')", n[0], n[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Transaction(ctx, func(ctx context.Context) error { return addArtistCredits(ctx) }); err == nil {
		t.Fatal("collision silently reassigned an identity")
	}
	c.AssertDatabaseCount("artists", 2)
	n, err := db.SelectOne[int](ctx, "select count(*) from sqlite_master where name='song_collaborators'")
	if err != nil || n != 0 {
		t.Fatal("partial migration survived", err)
	}
}

func migrationsBefore(name string) []db.Migration {
	for i, m := range All {
		if m.Name == name {
			return All[:i]
		}
	}
	panic("unknown migration: " + name)
}
