package feature_test

import (
	"app/actions"
	"app/models"
	"app/tests"
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestSitemapDatesTrackCollaboratorsAndReviewedLanguageChanges(t *testing.T) {
	c := tests.New(t)
	c.TravelTo(contentDate)
	input := song("original-collaboration")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{input}); err != nil {
		t.Fatal(err)
	}
	loc := "http://localhost:8510/chord/" + input.Slug
	c.Travel(time.Hour)
	input.Collaborators = []actions.ArtistInput{{Name: "Original Guest", Slug: "original-guest"}}
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{input}); err != nil {
		t.Fatal(err)
	}
	if got := sitemapDates(t, c)[loc]; got != "2026-12-08T01:15:00Z" {
		t.Fatalf("new collaborator date: %q", got)
	}
	c.Travel(time.Hour)
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{input}); err != nil {
		t.Fatal(err)
	}
	if got := sitemapDates(t, c)[loc]; got != "2026-12-08T01:15:00Z" {
		t.Fatal("rebuilding unchanged credit rows refreshed the date")
	}
	if _, err := db.Exec(c.Context(), "update songs set language='' where slug=?", input.Slug); err != nil {
		t.Fatal(err)
	}
	if got := sitemapDates(t, c)[loc]; got != "" {
		t.Fatal("untracked metadata change must omit stale date")
	}
	review := actions.LanguageReview{Slug: input.Slug, Language: "Indonesia", Revision: storedSong(t, c, input.Slug).Revision, ChordproSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(input.Chordpro)))}
	if _, err := actions.BackfillLanguages(c.Context(), []actions.LanguageReview{review}, false); err != nil {
		t.Fatal(err)
	}
	if got := sitemapDates(t, c)[loc]; got != "" {
		t.Fatal("dry run manufactured a date")
	}
	c.Travel(time.Hour)
	if _, err := actions.BackfillLanguages(c.Context(), []actions.LanguageReview{review}, true); err != nil {
		t.Fatal(err)
	}
	if got := sitemapDates(t, c)[loc]; got != "2026-12-08T03:15:00Z" {
		t.Fatalf("reviewed language edit date: %q", got)
	}
}

var contentDate = time.Date(2026, 12, 8, 8, 15, 0, 0, time.FixedZone("WITA", 8*60*60))

func sitemapDates(t *testing.T, c *laraveltest.Client) map[string]string {
	t.Helper()
	response := c.NewBrowser().Get("/sitemap.xml").AssertOK().AssertHeaderMissing("Set-Cookie").AssertHeader("Content-Type", "application/xml; charset=utf-8")
	var sitemap struct {
		XMLName xml.Name
		URLs    []struct {
			Loc     string `xml:"loc"`
			Lastmod string `xml:"lastmod"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal([]byte(response.Body), &sitemap); err != nil {
		t.Fatal(err)
	}
	if sitemap.XMLName.Space != "http://www.sitemaps.org/schemas/sitemap/0.9" {
		t.Fatalf("wrong namespace: %v", sitemap.XMLName)
	}
	out := map[string]string{}
	for _, item := range sitemap.URLs {
		if _, exists := out[item.Loc]; exists {
			t.Fatalf("duplicate sitemap URL: %s", item.Loc)
		}
		if item.Lastmod != "" {
			if _, err := time.Parse(time.RFC3339, item.Lastmod); err != nil {
				if _, dateErr := time.Parse(time.DateOnly, item.Lastmod); dateErr != nil {
					t.Fatalf("invalid lastmod: %q", item.Lastmod)
				}
			}
		}
		out[item.Loc] = item.Lastmod
	}
	return out
}

func TestSitemapDatesFollowSubstantiveEditorChangesAndKeepUnknownDatesEmpty(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	c.TravelTo(contentDate)
	form := adminSongForm(artist)
	form.Set("status", "published")
	form.Set("youtube_url", "https://www.youtube.com/watch?v=aqz-KE-bpKQ")
	c.ActingAs(&u).Post("/admin/songs", form).AssertValid()
	s := storedSong(t, c, form.Get("slug"))
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	loc := "http://localhost:8510/chord/" + form.Get("slug")
	if got := sitemapDates(t, c)[loc]; got != "2026-12-08T00:15:00Z" {
		t.Fatalf("new editorial content date=%q", got)
	}
	for link, date := range sitemapDates(t, c) {
		if link != loc && date != "" {
			t.Fatalf("invented historical/static/artist date for %s: %s", link, date)
		}
	}
	for index, edit := range []struct{ field, value string }{
		{"title", "Original revised title"}, {"chordpro", "{comment: Reff}\n[F]Original revised line"}, {"summary", "A new original summary."},
		{"background", "Original background."}, {"playing_notes", "Practice the new F entry."}, {"credits", "Original composition and chart."},
		{"source_url", "https://example.com/original"}, {"demo_url", "https://example.com/original-demo"},
		{"musical_key", "F"}, {"capo", "2"}, {"bpm", "90"}, {"release_year", "2024"}, {"language", "Bali"}, {"rights_note", "Original composition; revised attribution."},
	} {
		c.Travel(time.Hour)
		form.Set("revision", fmt.Sprint(storedSong(t, c, form.Get("slug")).Revision))
		form.Set(edit.field, edit.value)
		c.ActingAs(&u).Post(path, form).AssertValid()
		want := contentDate.Add(time.Duration(index+1) * time.Hour).UTC().Format(time.RFC3339)
		date := sitemapDates(t, c)[loc]
		if date != want {
			t.Fatalf("%s did not record a substantive edit: %q", edit.field, date)
		}
	}
	before := sitemapDates(t, c)[loc]
	for _, edit := range []struct{ field, value string }{{"featured", "1"}, {"genre", "Folk"}, {"chord_reference_url", "https://example.com/private-reference"}, {"youtube_url", "https://www.youtube.com/watch?v=abcdefghijk"}, {"title", form.Get("title")}} {
		c.Travel(time.Hour)
		form.Set("revision", fmt.Sprint(storedSong(t, c, form.Get("slug")).Revision))
		form.Set(edit.field, edit.value)
		c.ActingAs(&u).Post(path, form).AssertValid()
		if got := sitemapDates(t, c)[loc]; got != before {
			t.Fatalf("private/no-op %s advanced date to %s", edit.field, got)
		}
	}
	originalTitle := form.Get("title")
	form.Set("revision", "0")
	form.Set("title", "Stale overwrite")
	c.ActingAs(&u).Post(path, form).AssertInvalid("revision")
	if got := sitemapDates(t, c)[loc]; got != before {
		t.Fatal("stale save changed the date")
	}
	form.Set("title", originalTitle)
	for _, status := range []string{"draft", "ready"} {
		c.Travel(time.Hour)
		form.Set("status", status)
		form.Set("revision", fmt.Sprint(storedSong(t, c, form.Get("slug")).Revision))
		c.ActingAs(&u).Post(path, form).AssertValid()
		if _, exists := sitemapDates(t, c)[loc]; exists {
			t.Fatal("unpublished song leaked into sitemap")
		}
	}
	form.Set("status", "published")
	form.Set("revision", fmt.Sprint(storedSong(t, c, form.Get("slug")).Revision))
	c.ActingAs(&u).Post(path, form).AssertValid()
	if got := sitemapDates(t, c)[loc]; got != before {
		t.Fatal("status-only republication refreshed content date")
	}
}

func TestSitemapIgnoresBrowserLineEndingChanges(t *testing.T) {
	for _, test := range []struct {
		name, initialDate string
	}{
		{name: "historical"},
		{name: "dated", initialDate: "2026-12-08T00:15:00Z"},
		{name: "day-only", initialDate: "2026-12-08"},
		{name: "stale"},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := tests.New(t)
			u := adminUser(c)
			form := adminSongForm(artistID(t, c))
			form.Set("status", "published")
			form.Set("chordpro", "[C]Original first line\n[G]Original second line")
			form.Set("background", "Original first paragraph\nOriginal second paragraph")
			c.TravelTo(contentDate)
			c.ActingAs(&u).Post("/admin/songs", form).AssertValid()
			slug := form.Get("slug")
			s := storedSong(t, c, slug)
			switch test.name {
			case "historical":
				if _, err := db.Exec(c.Context(), "delete from song_content_dates where song_id=?", s.ID); err != nil {
					t.Fatal(err)
				}
			case "day-only":
				if _, err := db.Exec(c.Context(), "update song_content_dates set modified_at=? where song_id=?", test.initialDate, s.ID); err != nil {
					t.Fatal(err)
				}
			case "stale":
				if _, err := db.Exec(c.Context(), "update song_content_dates set content_hash=? where song_id=?", "stale", s.ID); err != nil {
					t.Fatal(err)
				}
			}
			loc := "http://localhost:8510/chord/" + slug
			path := fmt.Sprintf("/admin/songs/%d", s.ID)
			c.Travel(time.Hour)
			form.Set("revision", fmt.Sprint(s.Revision))
			form.Set("chordpro", "[C]Original first line\r\n[G]Original second line")
			form.Set("background", "Original first paragraph\r\nOriginal second paragraph")
			c.ActingAs(&u).Post(path, form).AssertValid()
			if got := sitemapDates(t, c)[loc]; got != test.initialDate {
				t.Fatalf("line-ending round trip changed lastmod: %q, want %q", got, test.initialDate)
			}
			c.Travel(time.Hour)
			form.Set("revision", fmt.Sprint(storedSong(t, c, slug).Revision))
			form.Set("release_year", "2022")
			c.ActingAs(&u).Post(path, form).AssertValid()
			if got := sitemapDates(t, c)[loc]; got != "2026-12-08T02:15:00Z" {
				t.Fatalf("meaningful metadata edit did not advance lastmod: %q", got)
			}
		})
	}
}

func TestSitemapDatesIgnoreUnchangedImportsViewsAndReadOnlyRegeneration(t *testing.T) {
	c := tests.New(t)
	c.TravelTo(contentDate)
	input := song("imported-original")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{input}); err != nil {
		t.Fatal(err)
	}
	loc := "http://localhost:8510/chord/" + input.Slug
	if got := sitemapDates(t, c)[loc]; got != "" {
		t.Fatal("new archive import must not invent a historical edit date")
	}
	c.Travel(time.Hour)
	input.Chordpro = "[F]Original corrected chart"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{input}); err != nil {
		t.Fatal(err)
	}
	before := sitemapDates(t, c)[loc]
	if before != "2026-12-08T01:15:00Z" {
		t.Fatalf("material import edit date: %q", before)
	}
	c.Travel(time.Hour)
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{input}); err != nil {
		t.Fatal(err)
	}
	if got := sitemapDates(t, c)[loc]; got != before {
		t.Fatal("identical import refreshed date")
	}
	u := adminUser(c)
	c.ActingAs(&u)
	id := storedSong(t, c, input.Slug).ID
	if _, err := db.Exec(c.Context(), "update songs set youtube_url=? where id=?", "https://www.youtube.com/watch?v=aqz-KE-bpKQ", id); err != nil {
		t.Fatal(err)
	}
	if err := actions.RecordYouTubeSnapshot(auth.WithUser(c.Context(), &u), id, actions.YouTubeSnapshotInput{YouTubeURL: "https://www.youtube.com/watch?v=aqz-KE-bpKQ", ViewsDisplay: "23000", CapturedOn: "2026-12-08", PublishedOn: "2020-01-01"}); err != nil {
		t.Fatal(err)
	}
	first := c.NewBrowser().Get("/sitemap.xml").AssertOK().Body
	c.Travel(time.Hour)
	second := c.NewBrowser().Get("/sitemap.xml").AssertOK().Body
	if first != second {
		t.Fatal("sitemap regeneration changed unchanged content dates")
	}
	c.NewBrowser().Head("/sitemap.xml").AssertOK().AssertHeaderMissing("Set-Cookie")
	if got := sitemapDates(t, c)[loc]; got != before {
		t.Fatal("view snapshot or request refreshed date")
	}
	input.Chordpro = "[G]A change rolled back with the batch"
	bad := song("bad-artist")
	bad.Artist = "Other Name"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{input, bad}); err == nil {
		t.Fatal("expected artist slug conflict")
	}
	if got := sitemapDates(t, c)[loc]; got != before {
		t.Fatal("failed import batch changed date")
	}
}

func TestSitemapDatesFollowArtistCreditLinksWithoutRefreshingForBiographyOnly(t *testing.T) {
	c := tests.New(t)
	c.TravelTo(contentDate)
	u := adminUser(c)
	artist := artistID(t, c)
	form := adminSongForm(artist)
	form.Set("status", "published")
	c.ActingAs(&u).Post("/admin/songs", form).AssertValid()
	loc := "http://localhost:8510/chord/" + form.Get("slug")
	before := sitemapDates(t, c)[loc]
	a, err := db.SelectOne[struct {
		Name, Slug string
		Revision   int
	}](c.Context(), "select name,slug,revision from artists where id=?", artist)
	if err != nil {
		t.Fatal(err)
	}
	c.Travel(time.Hour)
	artistForm := url.Values{"name": {a.Name}, "slug": {a.Slug}, "revision": {fmt.Sprint(a.Revision)}, "biography": {"A separate original artist biography."}}
	path := fmt.Sprintf("/admin/artists/%d", artist)
	c.ActingAs(&u).Post(path, artistForm).AssertValid()
	if got := sitemapDates(t, c)[loc]; got != before {
		t.Fatal("artist biography edit refreshed song")
	}
	c.Travel(time.Hour)
	artistForm.Set("name", "Original Renamed Artist")
	artistForm.Set("slug", "original-renamed-artist")
	artistForm.Set("revision", fmt.Sprint(a.Revision+1))
	c.ActingAs(&u).Post(path, artistForm).AssertValid()
	if got := sitemapDates(t, c)[loc]; got != "2026-12-08T02:15:00Z" {
		t.Fatalf("artist credit edit date: %q", got)
	}
	c.NewBrowser().Get("/chord/" + form.Get("slug")).AssertOK().AssertSee("Original Renamed Artist").AssertSeeHTML(`href="/artis/original-renamed-artist"`)
}

func TestSitemapOmitsStaleInvalidAndFutureDates(t *testing.T) {
	c := tests.New(t)
	c.TravelTo(contentDate)
	u := adminUser(c)
	artist := artistID(t, c)
	form := adminSongForm(artist)
	form.Set("status", "published")
	c.ActingAs(&u).Post("/admin/songs", form).AssertValid()
	id := storedSong(t, c, form.Get("slug")).ID
	loc := "http://localhost:8510/chord/" + form.Get("slug")
	for _, bad := range []string{
		"not-a-date", "2026-12-08 00:15:00", "2100-01-01T00:00:00Z", "0000-01-01T00:00:00Z",
		"2026-02-30", "2026-12-09", "0000-01-01",
	} {
		if _, err := db.Exec(c.Context(), "update song_content_dates set modified_at=? where song_id=?", bad, id); err != nil {
			t.Fatal(err)
		}
		if got := sitemapDates(t, c)[loc]; got != "" {
			t.Fatalf("invalid/future date leaked: %q", got)
		}
	}
	if _, err := db.Exec(c.Context(), "update song_content_dates set modified_at=? where song_id=?", "2026-12-08T08:15:00+08:00", id); err != nil {
		t.Fatal(err)
	}
	if got := sitemapDates(t, c)[loc]; got != "2026-12-08T00:15:00Z" {
		t.Fatalf("valid timezone must normalize to UTC, got %q", got)
	}
	if _, err := db.Exec(c.Context(), "update song_content_dates set modified_at=? where song_id=?", "2026-12-08", id); err != nil {
		t.Fatal(err)
	}
	if got := sitemapDates(t, c)[loc]; got != "2026-12-08" {
		t.Fatalf("day-only date must keep its original precision, got %q", got)
	}
	if _, err := db.Exec(c.Context(), "update songs set chordpro='[F]Untracked original change' where id=?", id); err != nil {
		t.Fatal(err)
	}
	if got := sitemapDates(t, c)[loc]; got != "" {
		t.Fatal("untracked content change must invalidate the old date")
	}
}

func TestSitemapDateSurvivesRawReviewReadyAndScheduledPublication(t *testing.T) {
	c, u, ids := rawQueueFixture(t, 1)
	id := ids[0]
	ctx := auth.WithUser(c.Context(), &u)
	if _, err := db.Exec(ctx, "delete from song_content_dates where song_id=?", id); err != nil {
		t.Fatal(err)
	}
	rawID, err := actions.SubmitRawChord(ctx, id, actions.RawChordInput{
		Revision: 1, Body: "[C]An original fixture line [G]returns home",
	})
	if err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("song_content_dates", 0)
	s, err := db.SelectOne[struct {
		ArtistID int64
		Slug     string
	}](c.Context(), "select artist_id,slug from songs where id=?", id)
	if err != nil {
		t.Fatal(err)
	}
	form := adminSongForm(s.ArtistID)
	form.Set("slug", s.Slug)
	form.Set("title", "Original queue 00")
	form.Set("status", "draft")
	form.Set("revision", "2")
	form.Set("youtube_url", "https://www.youtube.com/watch?v=Video000000")
	form.Set("summary", "An original practice summary.")
	form.Set("background", "An original scene about a lantern returning home.")
	form.Set("playing_notes", "Compare C to G, connect Am to F, and finish with G to C.")
	form.Set("credits", "Original fixture author.")
	form.Set("source_url", "https://example.invalid/original-song")
	path := fmt.Sprintf("/admin/songs/%d", id)
	c.ActingAs(&u).Post(path, form).AssertValid()
	c.AssertDatabaseCount("song_content_dates", 1)
	loc := "http://localhost:8510/chord/" + s.Slug
	if _, exists := sitemapDates(t, c)[loc]; exists {
		t.Fatal("private draft leaked into sitemap")
	}
	c.Travel(time.Hour)
	if err := actions.ReviewRawChord(auth.WithUser(c.Context(), &u), id, rawID, 3); err != nil {
		t.Fatal(err)
	}
	form.Set("revision", "3")
	form.Set("status", "ready")
	c.ActingAs(&u).Post(path, form).AssertValid()
	if _, exists := sitemapDates(t, c)[loc]; exists {
		t.Fatal("Ready song leaked into sitemap")
	}
	c.Travel(time.Hour)
	savedPublicationPlan(t, c)
	duePublications(t, c)
	publication := tickPublication(t, c)
	if publication == nil || publication.SongID != id {
		t.Fatal("reviewed fixture was not published")
	}
	if got := sitemapDates(t, c)[loc]; got != "2026-12-08T01:00:00Z" {
		t.Fatalf("publication lost or refreshed the observed edit date: %q", got)
	}
	c.Travel(time.Hour)
	form.Set("status", "published")
	form.Set("revision", fmt.Sprint(storedSong(t, c, s.Slug).Revision))
	form.Set("playing_notes", "Compare the new F entry with C, then practice a G to C cadence.")
	c.ActingAs(&u).Post(path, form).AssertValid()
	if got := sitemapDates(t, c)[loc]; got != "2026-12-08T04:00:00Z" {
		t.Fatalf("published substantive edit did not advance lastmod: %q", got)
	}
}

func TestSitemapDateDiagnosticsCountOnlyPublishedSongsAndNeverExposeStoredValues(t *testing.T) {
	c := tests.New(t)
	c.TravelTo(contentDate)
	inputs := []actions.SongInput{}
	for _, status := range []string{"valid", "day-only", "missing", "stale", "invalid", "future", "empty", "private"} {
		input := song("date-status-" + status)
		if status == "private" {
			input.Status = "draft"
		}
		inputs = append(inputs, input)
	}
	if err := actions.ImportSongs(c.Context(), inputs); err != nil {
		t.Fatal(err)
	}
	ids, err := db.Select[int64](c.Context(), "select id from songs order by id")
	if err != nil {
		t.Fatal(err)
	}
	hashes, err := models.SongContentHashes(c.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	for i, status := range []string{"valid", "day-only", "missing", "stale", "invalid", "future", "empty", "private"} {
		if status == "missing" {
			continue
		}
		hash, changed := hashes[ids[i]].Exact, "2026-12-08T00:00:00Z"
		switch status {
		case "day-only":
			changed = "2026-12-08"
		case "stale":
			hash = "v1:outdated-private-fingerprint"
		case "invalid", "private":
			changed = "unparseable-private-value"
		case "future":
			changed = "2100-01-01T00:00:00Z"
		case "empty":
			changed = ""
		}
		if _, err := db.Exec(c.Context(), "insert into song_content_dates(song_id,content_hash,modified_at) values(?,?,?)", ids[i], hash, changed); err != nil {
			t.Fatal(err)
		}
	}
	header := "valid=2; missing=1; stale=1; invalid=2; future=1"
	c.NewBrowser().Get("/sitemap.xml").AssertOK().AssertHeader("X-GumChord-Sitemap-Dates", header).AssertHeaderMissing("Set-Cookie")
	c.NewBrowser().Head("/sitemap.xml").AssertOK().AssertHeader("X-GumChord-Sitemap-Dates", header).AssertHeaderMissing("Set-Cookie")
	response := c.NewBrowser().Get("/sitemap.xml").AssertOK()
	response.AssertDontSee("date-status-private").AssertDontSee("outdated-private-fingerprint").AssertDontSee("unparseable-private-value")
	if got := sitemapDates(t, c)["http://localhost:8510/chord/date-status-valid"]; got != "2026-12-08T00:00:00Z" {
		t.Fatalf("valid record was not emitted: %q", got)
	}
	c.AssertDatabaseCount("song_content_dates", 7)
}
