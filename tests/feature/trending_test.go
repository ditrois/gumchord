package feature_test

import (
	"app/actions"
	"app/database/migrations"
	"app/models"
	"app/services"
	"app/support/charts"
	"app/tests"
	"fmt"
	"go.laravel.com/db"
	"io"
	"net/http"
	"strings"
	"testing"
)

type chartTransport func(*http.Request) (*http.Response, error)

func (f chartTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func chartSnapshot(offset int) []charts.Entry {
	entries := make([]charts.Entry, 100)
	for i := range entries {
		entries[i] = charts.Entry{Rank: i + 1, Artist: "Original Test Artist", Title: fmt.Sprintf("Original Test Track %d", i+offset+1), Track: fmt.Sprintf("%022d", i+offset+1)}
	}
	return entries
}

func TestTrendingMigrationBackfillsExistingSnapshotAndPreservesCatalogue(t *testing.T) {
	c := tests.New(t)
	s := song("existing-song-before-trending-upgrade")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "drop table trending_songs"); err != nil {
		t.Fatal(err)
	}
	entries := chartSnapshot(0)
	for _, entry := range entries {
		if _, err := db.Exec(c.Context(), "insert into chart_entries(rank,artist,title,track,updated_at)values(?,?,?,?,?)", entry.Rank, entry.Artist, entry.Title, entry.Track, "2026-12-07 23:37:53"); err != nil {
			t.Fatal(err)
		}
	}
	var migrated bool
	for _, migration := range migrations.All {
		if migration.Name == "2026_12_08_030000_create_trending_songs" {
			if err := migration.Run(c.Context()); err != nil {
				t.Fatal(err)
			}
			migrated = true
		}
	}
	if !migrated {
		t.Fatal("trending migration is not registered")
	}
	c.AssertDatabaseCount("trending_songs", 100)
	c.AssertDatabaseCount("chart_entries", 100)
	c.AssertDatabaseCount("songs", 1)
	c.AssertDatabaseHas("songs", db.Values{"slug": s.Slug, "status": "published", "chordpro": s.Chordpro, "language": s.Language})
	for _, entry := range entries {
		c.AssertDatabaseHas("trending_songs", db.Values{"track": entry.Track, "slug": charts.SongSlug(entry.Artist, entry.Title, entry.Track), "first_seen_at": "2026-12-07 23:37:53", "last_seen_at": "2026-12-07 23:37:53"})
	}
}

func TestTrendingPagesExistWithoutInventingOrPublishingChordContent(t *testing.T) {
	c := tests.New(t)
	entries := chartSnapshot(0)
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("songs", 0)
	c.AssertDatabaseCount("artists", 0)
	c.AssertDatabaseCount("trending_songs", 100)
	response := c.Get("/").AssertOK().AssertSee("Lagu trending minggu ini").AssertDontSee("Mulai dari sini.").AssertDontSee("Kenalan lewat lagu.").AssertDontSeeHTML(`href="https://open.spotify.com/`).AssertHeaderMissing("Set-Cookie")
	if count := strings.Count(string(response.Body), `href="/lagu/`); count != 100 {
		t.Fatalf("want 100 internal chart links, got %d", count)
	}
	for _, entry := range entries {
		slug := charts.SongSlug(entry.Artist, entry.Title, entry.Track)
		c.NewBrowser().Get("/lagu/"+slug).AssertOK().AssertSee(entry.Title).AssertSee("Chord untuk lagu ini belum tersedia").AssertHeader("X-Robots-Tag", "noindex, follow").AssertHeader("Cache-Control", "no-store").AssertHeaderMissing("Set-Cookie").AssertDontSeeHTML(`id="autoscroll"`).AssertDontSeeHTML(`id="komentar"`)
	}
	c.Get("/sitemap.xml").AssertOK().AssertDontSee("/lagu/")
	c.GetJSON("/api/v1/songs").AssertOK().AssertJSONPath("meta.total", 0)
	c.Get("/lagu/not-a-real-song").AssertNotFound().AssertHeader("Cache-Control", "no-store")
	slug := charts.SongSlug(entries[0].Artist, entries[0].Title, entries[0].Track)
	c.Get("/request-chord?trending="+slug).AssertOK().AssertSee("Saya ingin request chord lagu "+entries[0].Title+" dari "+entries[0].Artist).AssertSeeHTML(`value="http://localhost:8510/lagu/`+slug+`"`).AssertHeader("Cache-Control", "no-store, private")
	c.Get("/request-chord?trending=missing-song").AssertNotFound()
}

func TestPublicChartPagesHideRefreshMetadataAndPreserveRankings(t *testing.T) {
	c := tests.New(t)
	entries := chartSnapshot(0)
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
	const updatedAt = "2026-12-07 23:37:53"
	if _, err := db.Exec(c.Context(), "update chart_entries set updated_at=?", updatedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update trending_songs set last_seen_at=?", updatedAt); err != nil {
		t.Fatal(err)
	}
	s := song("chart-metadata-visibility")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	first := entries[0]
	trendingSlug := charts.SongSlug(first.Artist, first.Title, first.Track)
	for _, page := range []struct {
		path  string
		limit int
	}{
		{"/", 100},
		{"/chord/" + s.Slug, 40},
		{"/lagu/" + trendingSlug, 40},
	} {
		response := c.NewBrowser().Get(page.path).AssertOK().
			AssertSee("Lagu trending minggu ini").AssertSee(fmt.Sprintf("Top %d", page.limit)).
			AssertSeeHTML(`href="/lagu/` + trendingSlug + `"`).
			AssertHeaderMissing("Set-Cookie")
		for _, hidden := range []string{"Pembaruan mingguan", "Terakhir diperbarui", "Terakhir masuk daftar", "Sumber Kworb", "Sumber peringkat", charts.Source, updatedAt} {
			response.AssertDontSeeHTML(hidden)
		}
		if count := strings.Count(string(response.Body), `class="chart-rank"`); count != page.limit {
			t.Fatalf("%s: want %d ranked links, got %d", page.path, page.limit, count)
		}
	}
	c.AssertDatabaseCount("chart_entries", 100)
	c.AssertDatabaseCount("trending_songs", 100)
	c.AssertDatabaseHas("chart_entries", db.Values{"rank": 1, "track": first.Track, "updated_at": updatedAt})
	c.AssertDatabaseHas("trending_songs", db.Values{"track": first.Track, "last_seen_at": updatedAt})
}

func TestTrendingPagePersistsWhenItLeavesTheChartAndUsesPublishedCanonicalWhenAvailable(t *testing.T) {
	c := tests.New(t)
	entries := chartSnapshot(0)
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
	first := entries[0]
	slug := charts.SongSlug(first.Artist, first.Title, first.Track)
	entries[0].Title = "Renamed Original Test Track"
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("trending_songs", 100)
	c.Get("/lagu/" + slug).AssertOK().AssertSee("Renamed Original Test Track")
	c.Get("/").AssertOK().AssertSeeHTML(`href="/lagu/` + slug + `"`)
	if err := actions.ReplaceChart(c.Context(), chartSnapshot(100)); err != nil {
		t.Fatal(err)
	}
	c.Get("/lagu/" + slug).AssertOK().AssertSee("PERNAH MASUK DAFTAR TREN")
	c.AssertDatabaseCount("trending_songs", 200)
	s := song("published-original-test-track")
	s.Title = entries[0].Title
	s.Artist = first.Artist
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	c.NewBrowser().WithoutRedirects().Get("/lagu/"+slug).AssertRedirect("/chord/"+s.Slug).AssertHeader("Cache-Control", "no-store")
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
	c.Get("/").AssertOK().AssertSeeHTML(`href="/chord/` + s.Slug + `"`).AssertDontSeeHTML(`href="/lagu/` + slug + `"`)
	c.Get("/chord/" + s.Slug).AssertOK().AssertSee("Lagu trending minggu ini").AssertDontSeeHTML(`href="https://open.spotify.com/`)
}

func TestTrendingMetadataNeverExposesMatchingPrivateDraft(t *testing.T) {
	c := tests.New(t)
	entries := chartSnapshot(0)
	s := song("private-trending-draft")
	s.Artist = entries[0].Artist
	s.Title = entries[0].Title
	s.Status = "draft"
	s.Chordpro = "[C]Private lyrics that must never be exposed"
	s.RightsNote = "Private internal rights note"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
	slug := charts.SongSlug(entries[0].Artist, entries[0].Title, entries[0].Track)
	c.Get("/lagu/" + slug).AssertOK().AssertSee("Chord untuk lagu ini belum tersedia").AssertDontSee("Private lyrics").AssertDontSee("Private internal rights note").AssertDontSee(s.Slug)
	c.Get("/").AssertOK().AssertDontSee(s.Slug)
	c.Get("/chord/" + s.Slug).AssertNotFound()
	c.GetJSON("/api/v1/songs/" + s.Slug).AssertNotFound()
	c.AssertDatabaseHas("songs", db.Values{"slug": s.Slug, "status": "draft", "chordpro": s.Chordpro})
}

func TestChartReplacementsRejectBadSnapshotsAndRollBackPageCreation(t *testing.T) {
	c := tests.New(t)
	entries := chartSnapshot(0)
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"partial", "rank", "duplicate", "track", "title"} {
		bad := chartSnapshot(100)
		switch kind {
		case "partial":
			bad = bad[:99]
		case "rank":
			bad[1].Rank = 1
		case "duplicate":
			bad[1].Track = bad[0].Track
		case "track":
			bad[0].Track = strings.Repeat("/", 22)
		case "title":
			bad[0].Title = " "
		}
		if err := actions.ReplaceChart(c.Context(), bad); err == nil {
			t.Fatalf("accepted %s snapshot", kind)
		}
		c.AssertDatabaseCount("trending_songs", 100)
		c.AssertDatabaseHas("chart_entries", db.Values{"rank": 1, "track": entries[0].Track})
	}
	if _, err := db.Exec(c.Context(), `create trigger fail_chart_refresh before insert on chart_entries when new.rank=50 begin select raise(abort,'test refresh failure'); end`); err != nil {
		t.Fatal(err)
	}
	if err := actions.ReplaceChart(c.Context(), chartSnapshot(100)); err == nil {
		t.Fatal("accepted failed DB write")
	}
	c.AssertDatabaseCount("trending_songs", 100)
	c.AssertDatabaseCount("chart_entries", 100)
	c.AssertDatabaseHas("chart_entries", db.Values{"rank": 1, "track": entries[0].Track})
	c.AssertDatabaseMissing("trending_songs", db.Values{"track": chartSnapshot(100)[0].Track})
}

func TestTrendingMetadataIsEscapedAndDifferentRecordingsKeepDistinctURLs(t *testing.T) {
	c := tests.New(t)
	entries := chartSnapshot(0)
	entries[0].Artist = `<script>bad</script>`
	entries[0].Title = `<img src=x onerror=bad>`
	entries[1].Artist = entries[0].Artist
	entries[1].Title = entries[0].Title
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
	if charts.SongSlug(entries[0].Artist, entries[0].Title, entries[0].Track) == charts.SongSlug(entries[1].Artist, entries[1].Title, entries[1].Track) {
		t.Fatal("distinct recordings collided")
	}
	slug := charts.SongSlug(entries[0].Artist, entries[0].Title, entries[0].Track)
	c.Get("/lagu/" + slug).AssertOK().AssertDontSeeHTML(`<script>bad</script>`).AssertDontSeeHTML(`<img src=x onerror=bad>`).AssertSeeHTML(`&lt;script&gt;bad&lt;/script&gt;`)
	rows, err := models.Chart(c.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if !strings.HasPrefix(row.URL, "/lagu/") {
			t.Fatal(row.URL)
		}
	}
}

func TestWeeklyChartCommandBuildsLocalPagesAndRetainsSnapshotOnUpstreamFailure(t *testing.T) {
	c := tests.New(t)
	var html strings.Builder
	html.WriteString("<table>")
	for _, entry := range chartSnapshot(0) {
		fmt.Fprintf(&html, `<tr><td>%d</td><td>=</td><td><a href="../artist/test.html">%s</a> - <a href="../track/%s.html">%s</a></td></tr>`, entry.Rank, entry.Artist, entry.Track, entry.Title)
	}
	html.WriteString("</table>")
	body := html.String()
	services.From(c.Context()).HTTP = &http.Client{Transport: chartTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != charts.Source {
			t.Fatalf("unexpected source %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	c.Command("charts:sync").AssertSuccessful()
	c.AssertDatabaseCount("trending_songs", 100)
	c.AssertDatabaseCount("chart_entries", 100)
	body = "upstream partial response"
	c.Command("charts:sync").AssertFailed()
	c.AssertDatabaseCount("trending_songs", 100)
	c.AssertDatabaseCount("chart_entries", 100)
}
