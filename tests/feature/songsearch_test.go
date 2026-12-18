package feature_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"testing"

	"app/actions"
	"app/models"
	"app/tests"
	"go.laravel.com/db"
)

func TestIndexedSearchKeepsLiteralMatchingAndPagination(t *testing.T) {
	c := tests.New(t)
	literal := song("literal-search")
	literal.Title = `U2 Café "mix" 75%_ready`
	other := song("similar-search")
	other.Title = "U2 Cafe remix 75xxready"
	other.Artist, other.ArtistSlug = "Other Original", "other-original"
	inputs := []actions.SongInput{literal, other}
	for i := range 25 {
		input := song(fmt.Sprintf("paginated-%02d", i))
		input.Title = fmt.Sprintf("Serenade %02d", i)
		inputs = append(inputs, input)
	}
	otherMatch := other
	otherMatch.Slug, otherMatch.Title = "serenade-other", "Serenade Other"
	inputs = append(inputs, otherMatch)
	if err := actions.ImportSongs(c.Context(), inputs); err != nil {
		t.Fatal(err)
	}

	for _, query := range []string{`"mix"`, "%_ready", "Café", "fé", "75\\xx"} {
		path := "/chord?q=" + url.QueryEscape(query)
		response := c.Get(path).AssertOK().AssertDontSeeHTML(`href="/chord/similar-search"`)
		if query == "75\\xx" {
			response.AssertSee("0 chord ditemukan")
		} else {
			response.AssertSeeHTML(`href="/chord/literal-search"`)
		}
	}
	c.Get("/chord?q=U2").AssertOK().AssertSee("2 chord ditemukan")
	c.Get("/chord?q=CAF%C3%89").AssertOK().AssertSee("0 chord ditemukan")

	c.Get("/chord?q=renade").AssertOK().AssertSee("26 chord ditemukan").
		AssertSeeHTML(`href="/chord/serenade-other"`).AssertDontSeeHTML(`href="/chord/paginated-00"`)
	c.Get("/chord?q=renade&page=2").AssertOK().AssertSee("26 chord ditemukan").
		AssertSeeHTML(`href="/chord/paginated-01"`).AssertSeeHTML(`href="/chord/paginated-00"`).
		AssertDontSeeHTML(`href="/chord/serenade-other"`)
	c.Get("/artis/studio-latihan?q=renade&page=2").AssertOK().AssertSee("25 chord ditemukan").
		AssertSeeHTML(`href="/chord/paginated-00"`).AssertDontSeeHTML(`href="/chord/paginated-01"`)
	c.Get("/chord?q=renade&page=3").AssertNotFound()
}

func TestIndexedSearchTracksCatalogChangesAndRollback(t *testing.T) {
	c := tests.New(t)
	ctx := c.Context()
	input := song("indexed-edit")
	input.Title = "Lentera Draf"
	input.Status = "draft"
	if err := actions.ImportSongs(ctx, []actions.SongInput{input}); err != nil {
		t.Fatal(err)
	}
	id := storedSong(t, c, input.Slug).ID
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	search := func(query string, found bool) {
		t.Helper()
		rows, total, err := models.Songs(ctx, models.Filters{Query: query})
		if err != nil {
			t.Fatal(err)
		}
		if found && (total != 1 || len(rows) != 1 || rows[0].ID != id) || !found && (total != 0 || len(rows) != 0) {
			t.Fatalf("search %q, want found=%v, got %d rows, total %d", query, found, len(rows), total)
		}
	}

	search("Lentera", false)
	exec("update songs set status='ready' where id=?", id)
	search("Lentera", false)
	exec("update songs set status='published' where id=?", id)
	search("Lentera", true)
	exec("update songs set title='Cahaya Baru' where id=?", id)
	search("Lentera", false)
	search("Cahaya", true)

	exec("insert into artists(id,name,slug,aliases) values(90,'Tamu Asli','tamu-asli','Bayang Lama'),(91,'Tamu Kedua','tamu-kedua','Bayang Lain')")
	exec("insert into song_collaborators(song_id,artist_id,position) values (?,90,1)", id)
	search("Tamu Asli", true)
	search("yang Lama", true)
	exec("update artists set name='Tamu Baru',aliases='Jejak Pagi' where id=90")
	search("Tamu Asli", false)
	search("Bayang Lama", false)
	search("Tamu Baru", true)
	search("jak Pag", true)
	exec("update song_collaborators set artist_id=91 where song_id=? and artist_id=90", id)
	search("Jejak Pagi", false)
	search("Bayang Lain", true)

	abort := errors.New("abort the catalog update")
	err := db.Transaction(ctx, func(tx context.Context) error {
		if _, err := db.Exec(tx, "update songs set title='Lagu Batal' where id=?", id); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatalf("expected rollback, got %v", err)
	}
	search("Lagu Batal", false)
	search("Cahaya", true)

	exec("delete from artists where id=91")
	search("Bayang Lain", false)
	exec("update songs set status='draft' where id=?", id)
	search("Cahaya", false)
	exec("update songs set status='published' where id=?", id)
	search("Cahaya", true)
	exec("delete from songs where id=?", id)
	search("Cahaya", false)
	c.AssertDatabaseCount("song_search", 0)
}
