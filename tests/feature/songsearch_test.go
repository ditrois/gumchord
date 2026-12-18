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

	for _, query := range []string{`"mix"`, "%_ready", "fé", "75\\xx"} {
		path := "/chord?q=" + url.QueryEscape(query)
		response := c.Get(path).AssertOK().AssertDontSeeHTML(`href="/chord/similar-search"`)
		if query == "75\\xx" {
			response.AssertSee("0 chord ditemukan")
		} else {
			response.AssertSeeHTML(`href="/chord/literal-search"`)
		}
	}
	c.Get("/chord?q=U2").AssertOK().AssertSee("2 chord ditemukan")
	c.Get("/chord?q=CAF%C3%89").AssertOK().AssertSee("2 chord ditemukan").
		AssertSeeHTML(`href="/chord/literal-search"`).AssertSeeHTML(`href="/chord/similar-search"`)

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
	c.AssertDatabaseCount("song_search_words", 0)
}

func TestSearchRelevanceAndTypoFallback(t *testing.T) {
	c := tests.New(t)
	ctx := c.Context()
	inputs := []struct{ title, artist, artistSlug, slug, status string }{
		{"Komang", "Raim Laode", "raim-laode", "komang", "published"},
		{"Komang Live", "Raim Laode", "raim-laode", "komang-live", "published"},
		{"Komang", "Cover Band", "cover-band", "komang-cover", "published"},
		{"Melawan Restu", "Mahalini", "mahalini", "melawan-restu", "published"},
		{"Unsent Song", "Mahalina", "mahalina", "mahalina-draft", "draft"},
		{"Tandara", "Band Empat", "band-empat", "ready-song", "ready"},
		{"Hari Baru", "K!S", "kis", "kis-hari", "published"},
		{"New Year’s Day", "U2", "u2", "u2-new-year", "published"},
		{"Cafe", "The Trio", "the-trio", "plain-cafe", "published"},
		{"Café", "The Trio", "the-trio", "accented-cafe", "published"},
		{"Peach", "Voice", "voice", "peach", "published"},
		{"Peace", "Voice", "voice", "peace", "published"},
		{"Lentera Pagi", "Voice", "voice", "lentera-pagi", "published"},
		{"Lenteraku Pagi", "Voice", "voice", "lenteraku-pagi", "published"},
	}
	for _, item := range inputs {
		input := song(item.slug)
		input.Title, input.Artist, input.ArtistSlug, input.Status = item.title, item.artist, item.artistSlug, item.status
		if input.Status == "ready" {
			input.Status = "draft"
		}
		if err := actions.ImportSongs(ctx, []actions.SongInput{input}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(ctx, "update songs set status='ready' where slug='ready-song'"); err != nil {
		t.Fatal(err)
	}
	search := func(query, want, suggestion string) {
		t.Helper()
		rows, total, hint, err := models.SearchSongs(ctx, models.Filters{Query: query})
		first := ""
		if len(rows) > 0 {
			first = rows[0].Slug
		}
		if err != nil || first != want || hint != suggestion || (want == "" && total != 0) {
			t.Fatalf("%q got first=%q, total=%d, suggestion=%q, error=%v", query, first, total, hint, err)
		}
	}
	search("Komang", "komang-cover", "")
	search("raim  laode komang", "komang", "")
	search("komang laode", "komang-live", "")
	search("komnag", "komang-cover", "komang")
	search("mahailni", "melawan-restu", "mahalini")
	search("mahalini", "melawan-restu", "")
	search("Mahalina", "melawan-restu", "mahalini")
	search("tandara", "", "")
	search("K!S", "kis-hari", "")
	search("K!S Hari Baru", "kis-hari", "")
	search("U2", "u2-new-year", "")
	search("Cafe", "plain-cafe", "")
	search("CAFE\u0301", "accented-cafe", "")
	search("peacc", "", "")
	search("K!X", "", "")
	search("ko", "komang-cover", "")
	search("lentera pa", "lentera-pagi", "")

	c.Get("/chord?q=mahailni").AssertOK().AssertSee("Maksud Anda").
		AssertSeeHTML(`href="/chord?q=mahalini"`).AssertSeeHTML(`value="mahailni"`)
	c.Get("/artis/cover-band?q=mahailni").AssertOK().AssertSee("0 chord ditemukan").AssertDontSee("Maksud Anda")
}

func TestSearchPopularityUsesCurrentAndUnambiguousSignals(t *testing.T) {
	c := tests.New(t)
	ctx := c.Context()
	for _, entry := range []struct{ slug, title string }{
		{"quiet", "Quiet Sky"},
		{"old-snapshot", "Old Sky"},
		{"video", "Video Sky"},
		{"spotify", "Chart Sky"},
		{"cover", "Cover Sky"},
		{"obsolete-video", "Obsolete Sky"},
		{"partial", "Quiet Sky Acoustic"},
	} {
		input := song(entry.slug)
		input.Title = entry.title
		if err := actions.ImportSongs(ctx, []actions.SongInput{input}); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(statement string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, statement, args...); err != nil {
			t.Fatal(err)
		}
	}
	const freshViews = `insert into youtube_snapshots(song_id,youtube_url,views,views_display,approximate,captured_on)
		select id,'video-current',?,'test',0,date('now',?) from songs where slug=?`
	exec("update songs set youtube_url='video-current' where slug in ('video','old-snapshot','obsolete-video','partial')")
	exec(freshViews, 90_000_000, "+0 days", "video")
	exec(freshViews, 100_000_000, "-91 days", "old-snapshot")
	exec(freshViews, 100_000_000, "+0 days", "obsolete-video")
	exec(freshViews, 100_000_000, "+0 days", "partial")
	exec("update songs set youtube_url='video-changed' where slug='obsolete-video'")
	exec(`insert into chart_entries(rank,artist,title,track,updated_at) values
		(1,'Studio Latihan','Chart Sky','spotify-track-1',datetime('now')),
		(2,'Different Artist','Cover Sky','spotify-track-2',datetime('now')),
		(3,'Studio Latihan','Obsolete Sky','spotify-track-3',datetime('now','-15 days'))`)

	check := func(f models.Filters, want ...string) {
		t.Helper()
		rows, _, err := models.Songs(ctx, f)
		if err != nil || len(rows) < len(want) || (len(want) == 0 && len(rows) > 0) {
			t.Fatalf("query %q: results=%d error=%v", f.Query, len(rows), err)
		}
		for i, title := range want {
			if rows[i].Slug != title {
				t.Fatalf("query %q: result %d was %s, want %s", f.Query, i+1, rows[i].Slug, title)
			}
		}
	}
	check(models.Filters{Query: "Studio Latihan"}, "spotify", "partial", "video", "old-snapshot", "obsolete-video")
	check(models.Filters{Query: "Quiet Sky"}, "quiet", "partial")
	check(models.Filters{}, "partial", "obsolete-video")
	check(models.Filters{Query: "Studio Latihan", Language: "non-existent"})
	exec("insert into chart_entries(rank,artist,title,track,updated_at) values(4,'Studio Latihan','Chart Sky','other-track',datetime('now'))")
	check(models.Filters{Query: "Studio Latihan"}, "partial", "video", "old-snapshot", "obsolete-video")
	exec("delete from chart_entries where track='other-track'")

	duplicate := song("duplicate-chart")
	duplicate.Title = "Chart Sky"
	if err := actions.ImportSongs(ctx, []actions.SongInput{duplicate}); err != nil {
		t.Fatal(err)
	}
	check(models.Filters{Query: "Studio Latihan"}, "partial", "video", "old-snapshot", "duplicate-chart")
	check(models.Filters{Query: "Chart Sky"}, "duplicate-chart", "spotify")
}

func TestLiteralResultsComeBeforeFuzzyMatchesAcrossPages(t *testing.T) {
	c := tests.New(t)
	ctx := c.Context()
	literal := song("literal-komnag")
	literal.Title = "Akkomnag"
	inputs := []actions.SongInput{literal}
	for i := range 25 {
		input := song(fmt.Sprintf("correction-%02d", i))
		input.Title = fmt.Sprintf("Komang %02d", i)
		inputs = append(inputs, input)
	}
	if err := actions.ImportSongs(ctx, inputs); err != nil {
		t.Fatal(err)
	}

	first, total, suggestion, err := models.SearchSongs(ctx, models.Filters{Query: "komnag"})
	if err != nil || total != 25 || suggestion != "komang" || len(first) != 24 || first[0].Slug != literal.Slug {
		t.Fatalf("first page: results=%d total=%d suggestion=%q err=%v", len(first), total, suggestion, err)
	}
	second, total, _, err := models.SearchSongs(ctx, models.Filters{Query: "komnag", Page: 2})
	if err != nil || total != 25 || len(second) != 1 || second[0].Slug != "correction-01" {
		t.Fatalf("second page: %v, total=%d err=%v", second, total, err)
	}
}
