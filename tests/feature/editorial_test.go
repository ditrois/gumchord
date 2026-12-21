package feature_test

import (
	"app/actions"
	"app/models"
	"app/tests"
	"fmt"
	"go.laravel.com/db"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestEditorialContentPersistsAndStaysPrivateUntilPublication(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := url.Values{"name": {"Editorial Artist"}, "slug": {"editorial-artist"}, "revision": {"0"},
		"summary": {"An original artist profile."}, "biography": {"Original biography <script>alert(1)</script>"},
		"influences": {"Acoustic traditions"}, "discography": {"Original Record (2024)"}, "official_url": {"https://example.com/artist"},
		"source_notes": {"Interview with the artist, with permission."}, "aliases": {"Alias Studio"}}
	c.ActingAs(&u).Post("/admin/artists", artist).AssertValid()
	a, err := db.SelectOne[struct {
		ID       int64
		Revision int
	}](c.Context(), "select id,revision from artists where slug=?", "editorial-artist")
	if err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Get(fmt.Sprintf("/admin/artists/%d/edit", a.ID)).AssertOK().AssertSee("Original biography").AssertSee("Alias Studio")
	c.NewBrowser().Get("/artis/editorial-artist").AssertNotFound()
	form := adminSongForm(a.ID)
	for key, value := range map[string]string{"summary": "Learn this original song with a reviewed arrangement.", "background": "A story about returning home <script>alert(2)</script>\n\n" + fullSongStory,
		"playing_notes": "Use a gentle down-up pattern.\r\n\r\n## Pola iringan\r\nStart with one soft downstroke.\r\n\r\n## Latihan bagian sulit\r\nCheck each bass note <first>.\r\n\r\n" + fullPracticeNotes, "credits": "Written and arranged by Editorial Artist.", "source_url": "https://example.com/song",
		"demo_url": "https://example.com/demo", "reviewer": "Test musician", "reviewed_on": "2024-01-02", "release_year": "2024", "bpm": "90", "capo": "2"} {
		form.Set(key, value)
	}
	c.ActingAs(&u).Post("/admin/songs", form).AssertValid()
	s := storedSong(t, c, "new-studio-song")
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "background": form.Get("background"), "bpm": 90, "capo": 2, "reviewer": "Test musician"})
	c.ActingAs(&u).Get(fmt.Sprintf("/admin/songs/%d/edit", s.ID)).AssertOK().AssertSee("Use a gentle down-up pattern.").AssertSee("## Pola iringan").AssertSeeHTML(`value="90"`)
	c.NewBrowser().Get("/chord/new-studio-song").AssertNotFound()
	c.NewBrowser().Get("/artis/editorial-artist").AssertNotFound()
	c.NewBrowser().Get("/sitemap.xml").AssertDontSee("new-studio-song").AssertDontSee("editorial-artist")
	form.Set("status", "published")
	form.Set("revision", fmt.Sprint(s.Revision))
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), form).AssertValid()
	c.NewBrowser().Get("/chord/new-studio-song").AssertOK().AssertSee("Use a gentle down-up pattern.").
		AssertSeeHTML(`<h3 class="practice-heading">Pola iringan</h3>`).
		AssertSeeHTML(`<h3 class="practice-heading">Latihan bagian sulit</h3>`).
		AssertSee("Start with one soft downstroke.").
		AssertSeeHTML("Check each bass note &lt;first&gt;").
		AssertDontSee("## Pola iringan").
		AssertSee("90 BPM").AssertSee("Fret 2").AssertSee("Test musician").AssertSeeHTML(`href="https://example.com/demo"`).AssertSeeHTML("&lt;script&gt;").AssertDontSeeHTML("<script>alert(2)")
	c.NewBrowser().Get("/artis/editorial-artist").AssertOK().AssertSee("Original biography").AssertSee("Acoustic traditions").AssertSeeHTML("&lt;script&gt;").AssertDontSeeHTML("<script>alert(1)")
	c.NewBrowser().Get("/chord?q=Alias%20Studio").AssertOK().AssertSee("New Studio Song")
	artist.Set("revision", fmt.Sprint(a.Revision))
	artist.Set("biography", "Updated original biography")
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/artists/%d", a.ID), artist).AssertValid()
	c.NewBrowser().Get("/artis/editorial-artist").AssertOK().AssertSee("Updated original biography")
	form.Set("revision", "2")
	form.Set("status", "draft")
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), form).AssertValid()
	c.NewBrowser().Get("/artis/editorial-artist").AssertNotFound()
}

func TestEditorialValidationRejectsUnsafeLinksAndUnverifiableReviewDates(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	form := adminSongForm(artist)
	for key, value := range map[string]string{"source_url": "javascript:alert(1)", "demo_url": "http://example.com/demo", "reviewer": "Reviewer", "reviewed_on": "2100-01-01", "summary": strings.Repeat("a", 321), "bpm": "301", "capo": "13", "release_year": "1700"} {
		form.Set(key, value)
	}
	c.ActingAs(&u).Post("/admin/songs", form).AssertInvalid("source_url", "demo_url", "reviewed_on", "summary", "bpm", "capo", "release_year")
	c.AssertDatabaseCount("songs", 8)
	form = adminSongForm(artist)
	form.Set("reviewer", "Reviewer")
	c.ActingAs(&u).Post("/admin/songs", form).AssertInvalid("reviewed_on")
	form = adminSongForm(artist)
	form.Set("reviewed_on", "2024-01-01")
	c.ActingAs(&u).Post("/admin/songs", form).AssertInvalid("reviewer")
	c.ActingAs(&u).Post("/admin/artists", url.Values{"name": {"Bad"}, "slug": {"bad"}, "official_url": {"javascript:alert(1)"}}).AssertInvalid("official_url")
}

func TestStaleEditorialSaveCannotOverwriteNewNotes(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	form := adminSongForm(artist)
	c.ActingAs(&u).Post("/admin/songs", form).AssertValid()
	s := storedSong(t, c, "new-studio-song")
	form.Set("revision", "1")
	form.Set("playing_notes", "New reviewed arrangement")
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	c.ActingAs(&u).Post(path, form).AssertValid()
	form.Set("playing_notes", "Stale text")
	c.ActingAs(&u).Post(path, form).AssertInvalid("revision")
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "playing_notes": "New reviewed arrangement"})
}

func TestEditorialFieldsRemainOptionalForExistingSongs(t *testing.T) {
	c := tests.New(t)
	c.Seed("demo")
	s, err := models.SongBySlug(c.Context(), "pulang-pelan-pelan")
	if err != nil {
		t.Fatal(err)
	}
	if s.Background != "" || s.BPM != 0 {
		t.Fatal("existing songs gained invented editorial data")
	}
	c.Get("/chord/pulang-pelan-pelan").AssertOK().AssertDontSee("Cerita di balik lagu").AssertDontSee("Ditinjau oleh")
}

func TestReviewDateUsesWITAAroundMidnight(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	c.TravelTo(time.Date(2026, 12, 6, 16, 30, 0, 0, time.UTC))
	form := adminSongForm(artist)
	form.Set("reviewer", "Musician")
	form.Set("reviewed_on", "2026-12-07")
	c.ActingAs(&u).Post("/admin/songs", form).AssertValid()
	form.Set("slug", "tomorrow-review")
	form.Set("reviewed_on", "2026-12-08")
	c.ActingAs(&u).Post("/admin/songs", form).AssertInvalid("reviewed_on")
}

func TestListeningCueBelongsToVerifiedRecording(t *testing.T) {
	c := tests.New(t)
	const slug = "mahalini-buru-buru"
	const officialURL = "https://www.youtube.com/watch?v=SydRcrZ166A"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{song(slug), song("another-source-song")}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set listening_url=?, listening_start=169, listening_note=? where slug=?", officialURL, "Sekitar 2:51, dengarkan reff terakhir dari E ke F.", slug); err != nil {
		t.Fatal(err)
	}
	c.Get("/chord/" + slug).AssertOK().
		AssertSee("Dengarkan bagian ini").
		AssertSee("2:49 · Buka rekaman").
		AssertSee("Sekitar 2:51").
		AssertSee("dari E ke F").
		AssertSeeHTML(`href="https://www.youtube.com/watch?v=SydRcrZ166A&amp;t=169s"`)
	c.Get("/chord/another-source-song").AssertOK().AssertDontSee("Dengarkan bagian ini")
	if _, err := db.Exec(c.Context(), "update songs set listening_url='',listening_start=null,listening_note='' where slug=?", slug); err != nil {
		t.Fatal(err)
	}
	c.Get("/chord/" + slug).AssertOK().AssertDontSee("Dengarkan bagian ini")
}

func TestStudioSavesPreviewsAndClearsOptionalSongGuidance(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	f := adminSongForm(artistID(t, c))
	f.Set("guidance_present", "1")
	f.Set("capo", "2")
	f.Set("alternate_capo", "0")
	f.Set("arrangement_note", "Practice without the capo.")
	f.Set("listening_url", "https://youtu.be/ABCDEFGHIJK?t=999")
	f.Set("listening_start", "0")
	f.Set("listening_note", "Listen for the first bass note <here>.")
	c.ActingAs(&u).Post("/admin/songs", f).AssertValid()
	s := storedSong(t, c, f.Get("slug"))
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	c.NewBrowser().Get("/chord/" + f.Get("slug")).AssertNotFound()
	c.ActingAs(&u).Get(path + "/edit").AssertOK().
		AssertSeeHTML(`name="alternate_capo" min="0" max="12" value="0"`).
		AssertSeeHTML(`name="listening_start" type="number" min="0" max="86399" value="0"`)
	c.ActingAs(&u).PostJSON("/admin/chord-preview", map[string]any{
		"chordpro": f.Get("chordpro"), "musical_key": "C", "capo": 2, "alternate_capo": 0,
		"listening_url": f.Get("listening_url"), "listening_start": 0, "listening_note": f.Get("listening_note"),
	}).AssertOK().AssertSee("Bentuk D tanpa capo").AssertSeeHTML("bass note &lt;here&gt;")
	f.Set("revision", "1")
	f.Set("status", "published")
	f.Set("listening_url", "https://example.invalid/not-a-video")
	c.ActingAs(&u).Post(path, f).AssertInvalid("listening_url")
	f.Set("listening_url", "https://youtu.be/ABCDEFGHIJK")
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.NewBrowser().Get("/chord/" + f.Get("slug")).AssertOK().AssertSee("Bentuk D tanpa capo").
		AssertSeeHTML(`href="https://www.youtube.com/watch?v=ABCDEFGHIJK&amp;t=0s"`)
	f.Set("revision", "2")
	for _, name := range []string{"alternate_capo", "arrangement_note", "listening_url", "listening_start", "listening_note"} {
		f.Set(name, "")
	}
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.NewBrowser().Get("/chord/" + f.Get("slug")).AssertOK().AssertDontSee("Pilihan aransemen").AssertDontSee("Dengarkan bagian ini")
}
