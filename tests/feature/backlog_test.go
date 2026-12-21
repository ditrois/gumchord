package feature_test

import (
	"app/actions"
	"app/database/factories"
	"app/handlers/admin"
	"app/tests"
	"fmt"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"net/url"
	"strings"
	"testing"
)

func backlogForm() url.Values {
	return url.Values{"language": {"Inggris"}, "artist": {"New Test Artist"}, "title": {"A Future Song"}, "youtube_url": {"https://youtu.be/AbC_dE-f123?t=42"}}
}

func TestBacklogCreatesAPrivateIncompleteDraftAndArtist(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	c.ActingAs(&u).Get("/admin/backlog").AssertOK().AssertSee("Tambah ke antrean").AssertSeeHTML(`name="_token"`)
	c.ActingAs(&u).Post("/admin/backlog", backlogForm()).AssertRedirect("/admin/backlog").AssertValid()
	c.AssertDatabaseCount("songs", 1)
	c.AssertDatabaseCount("artists", 1)
	c.AssertDatabaseHas("songs", db.Values{"title": "A Future Song", "status": "draft", "in_backlog": true, "youtube_url": "https://www.youtube.com/watch?v=AbC_dE-f123", "musical_key": "", "genre": "", "difficulty": "", "chordpro": "", "rights_note": ""})
	s, err := db.SelectOne[admin.SongRow](c.Context(), "select * from songs")
	if err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Get("/admin/backlog").AssertOK().AssertSee("A Future Song").AssertSee("New Test Artist").AssertSee("Belum ada chord").AssertSeeHTML(fmt.Sprintf(`href="/admin/songs/%d/edit"`, s.ID))
	c.ActingAs(&u).Get(fmt.Sprintf("/admin/songs/%d/edit", s.ID)).AssertOK().AssertSee("Antrean lagu").AssertSee("Buka referensi YouTube").AssertSeeHTML(`value="https://www.youtube.com/watch?v=AbC_dE-f123"`)
	for _, path := range []string{"/", "/chord", "/artis", "/sitemap.xml", "/api/v1/songs", "/api/v1/artists"} {
		c.NewBrowser().Get(path).AssertOK().AssertDontSee("A Future Song").AssertDontSee("New Test Artist")
	}
	c.NewBrowser().Get("/chord/" + s.Slug).AssertNotFound()
	c.NewBrowser().Get("/api/v1/songs/" + s.Slug).AssertNotFound()
}

func TestBacklogAccessAndInvalidIntakeCannotCreateRecords(t *testing.T) {
	c := tests.New(t)
	c.Get("/admin/backlog").AssertRedirect("/admin/login")
	c.PostJSON("/admin/backlog", map[string]string{}).AssertUnauthorized()
	u := c.Create(factories.User)
	c.ActingAs(&u).Get("/admin/backlog").AssertForbidden()
	c.ActingAs(&u).Post("/admin/backlog", backlogForm()).AssertForbidden()
	if _, _, err := actions.AddBacklogSong(auth.WithUser(c.Context(), &u), actions.BacklogInput{Language: "Inggris", Artist: "Denied", Title: "Denied", YouTubeURL: backlogForm().Get("youtube_url")}); err == nil {
		t.Fatal("direct non-admin intake allowed")
	}
	u = adminUser(c)
	c.ActingAs(&u).PostJSON("/admin/backlog", map[string]string{}).AssertStatus(422).AssertInvalid("artist", "title", "youtube_url")
	f := backlogForm()
	f.Set("artist", strings.Repeat("界", 161))
	f.Set("title", strings.Repeat("a", 201))
	f.Set("youtube_url", "https://youtube.com.evil.invalid/watch?v=AbC_dE-f123")
	c.ActingAs(&u).From("/admin/backlog").Post("/admin/backlog", f).AssertInvalid("artist", "title", "youtube_url").AssertSessionHasInput("title", f.Get("title"))
	c.AssertDatabaseCount("songs", 0)
	c.AssertDatabaseCount("artists", 0)
}

func TestBacklogCanBeCompletedOverSeveralSavesAndPublished(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	c.ActingAs(&u).Post("/admin/backlog", backlogForm()).AssertValid()
	s, err := db.SelectOne[admin.SongRow](c.Context(), "select * from songs")
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	f := url.Values{"language": {"Inggris"}, "title": {s.Title}, "artist_id": {fmt.Sprint(s.ArtistID)}, "slug": {s.Slug}, "status": {"draft"}, "revision": {"1"}, "youtube_url": {"https://m.youtube.com/watch?v=AbC_dE-f123&list=abc"}}
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "revision": 2, "chordpro": "", "status": "draft", "in_backlog": true})
	f.Set("revision", "2")
	f.Set("status", "published")
	c.ActingAs(&u).Post(path, f).AssertInvalid("musical_key", "difficulty", "chordpro", "rights_note")
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "revision": 2, "status": "draft"})
	f.Set("status", "draft")
	f.Set("chordpro", "[C]Original practice [G]song")
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.ActingAs(&u).Get("/admin/backlog?stage=working").AssertOK().AssertSee(s.Title).AssertSee("Dikerjakan")
	c.ActingAs(&u).Get("/admin/backlog?stage=pending").AssertDontSee(s.Title)
	f.Set("revision", "3")
	f.Set("status", "published")
	f.Set("musical_key", "C")
	f.Set("genre", "Akustik")
	f.Set("difficulty", "Pemula")
	f.Set("rights_note", "Original test composition.")
	f.Set("summary", fullSongSummary)
	f.Set("background", fullSongStory)
	f.Set("credits", "Original test composition by the fixture author.")
	f.Set("playing_notes", fullPracticeNotes)
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "revision": 4, "status": "published", "in_backlog": true})
	c.NewBrowser().Get("/chord/" + s.Slug).AssertOK().AssertSee(s.Title)
	c.ActingAs(&u).Get("/admin/backlog").AssertDontSee(s.Title)
	c.ActingAs(&u).Get("/admin/backlog?stage=published").AssertSee(s.Title).AssertSee("Terbit")
	f.Set("title", "Stale overwrite")
	c.ActingAs(&u).Post(path, f).AssertInvalid("revision")
	c.AssertDatabaseMissing("songs", db.Values{"title": "Stale overwrite"})
}

func TestBacklogReusesExistingArtistAndDraftWithoutOverwritingWork(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	f := adminSongForm(artist)
	c.ActingAs(&u).Post("/admin/songs", f).AssertValid()
	s := storedSong(t, c, "new-studio-song")
	name, err := db.SelectOne[string](c.Context(), "select name from artists where id=?", artist)
	if err != nil {
		t.Fatal(err)
	}
	intake := backlogForm()
	intake.Set("artist", "  "+strings.ReplaceAll(strings.ToUpper(name), " ", "   ")+" ")
	intake.Set("title", " New   Studio Song ")
	c.ActingAs(&u).Post("/admin/backlog", intake).AssertValid()
	c.AssertDatabaseCount("artists", 3)
	c.AssertDatabaseCount("songs", 9)
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "in_backlog": true, "chordpro": f.Get("chordpro"), "revision": 2})
	intake.Set("youtube_url", "https://www.youtube.com/shorts/AbC_dE-f123?feature=share")
	c.ActingAs(&u).Post("/admin/backlog", intake).AssertRedirect(fmt.Sprintf("/admin/songs/%d/edit", s.ID)).AssertValid()
	c.AssertDatabaseCount("songs", 9)
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "revision": 2, "title": f.Get("title"), "source_url": ""})
}

func TestBacklogDoesNotChangeExistingPublishedSongs(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	name, err := db.SelectOne[string](c.Context(), "select name from artists where id=?", artist)
	if err != nil {
		t.Fatal(err)
	}
	intake := backlogForm()
	intake.Set("artist", name)
	intake.Set("title", "Pulang Pelan-Pelan")
	s := storedSong(t, c, "pulang-pelan-pelan")
	c.ActingAs(&u).Post("/admin/backlog", intake).AssertRedirect(fmt.Sprintf("/admin/songs/%d/edit", s.ID))
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "in_backlog": false, "status": "published", "revision": s.Revision, "youtube_url": ""})
}

func TestBacklogFiltersSearchAndPaginationKeepTheStage(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	ctx := auth.WithUser(c.Context(), &u)
	for i := range 26 {
		_, _, err := actions.AddBacklogSong(ctx, actions.BacklogInput{Language: "Inggris", Artist: "Backlog Artist", Title: fmt.Sprintf("Queue %02d", i), YouTubeURL: fmt.Sprintf("https://youtu.be/Video%06d", i)})
		if err != nil {
			t.Fatal(err)
		}
	}
	c.ActingAs(&u).Get("/admin/backlog?stage=pending&q=Queue").AssertOK().AssertSee("Queue 25").AssertDontSee("Queue 00").AssertSeeHTML(`page=2&amp;q=Queue&amp;stage=pending`)
	c.ActingAs(&u).Get("/admin/backlog?stage=pending&q=Queue&page=2").AssertSee("Queue 00").AssertDontSee("Queue 25")
	c.ActingAs(&u).Get("/admin/backlog?q=Queue+%25").AssertDontSee("Queue 25")
	for _, path := range []string{"/admin/backlog?stage=wrong", "/admin/backlog?page=-1", "/admin/backlog?page=no"} {
		c.ActingAs(&u).Get(path).AssertStatus(400)
	}
}

func TestBacklogFiltersChordReferencesAlongsideSearchAndStage(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	ctx := auth.WithUser(c.Context(), &u)
	ids := map[string]int64{}
	for i, title := range []string{"Reference Pending", "Reference Missing", "Reference Whitespace", "Reference Working", "Other Pending"} {
		ref := "https://example.com/original-chord"
		if title == "Reference Missing" || title == "Reference Whitespace" {
			ref = ""
		}
		id, _, err := actions.AddBacklogSong(ctx, actions.BacklogInput{Language: "Inggris", Artist: "Filter Artist", Title: title, YouTubeURL: fmt.Sprintf("https://youtu.be/Video%06d", i), ChordReferenceURL: ref})
		if err != nil {
			t.Fatal(err)
		}
		ids[title] = id
	}
	if _, err := db.Exec(ctx, "update songs set chord_reference_url=? where id=?", " \t\n ", ids["Reference Whitespace"]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "update songs set chordpro='[C]Original test phrase' where id=?", ids["Reference Working"]); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Get("/admin/backlog?q=Reference&stage=pending&sort=views&chord_reference=with").AssertOK().AssertViewHas("Total", 1).AssertSee("Reference Pending").AssertDontSee("Reference Missing").AssertDontSee("Reference Whitespace").AssertDontSee("Reference Working").AssertDontSee("Other Pending").AssertSeeHTML(`<option value="with" selected>`)
	c.ActingAs(&u).Get("/admin/backlog?q=Reference&stage=pending&chord_reference=without").AssertOK().AssertViewHas("Total", 2).AssertSee("Reference Missing").AssertSee("Reference Whitespace").AssertDontSee("Reference Pending").AssertDontSee("Reference Working").AssertSeeHTML(`<option value="without" selected>`)
	c.ActingAs(&u).Get("/admin/backlog?q=Reference&stage=working&chord_reference=with").AssertOK().AssertViewHas("Total", 1).AssertSee("Reference Working").AssertDontSee("Reference Pending")
	c.ActingAs(&u).Get("/admin/backlog?q=Reference&stage=all").AssertOK().AssertViewHas("Total", 4).AssertSee("Reference Pending").AssertSee("Reference Missing").AssertSee("Reference Working").AssertSeeHTML(`<option value="" selected>Semua referensi chord</option>`)
	c.ActingAs(&u).Get("/admin/backlog?q=Reference&stage=working&chord_reference=without").AssertOK().AssertViewHas("Total", 0).AssertSee("Belum ada lagu untuk filter ini")
	c.AssertDatabaseHas("songs", db.Values{"id": ids["Reference Pending"], "chord_reference_url": "https://example.com/original-chord", "revision": 1, "status": "draft"})
}

func TestBacklogChordReferencePaginationPreservesAllFiltersAndViewOrder(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	ctx := auth.WithUser(c.Context(), &u)
	for _, reference := range []string{"with", "without"} {
		for i := range 26 {
			ref := ""
			if reference == "with" {
				ref = "https://example.com/original-chord"
			}
			video := fmt.Sprintf("https://youtu.be/Video%06d", i)
			id, _, err := actions.AddBacklogSong(ctx, actions.BacklogInput{Language: "Inggris", Artist: "Pagination Artist", Title: fmt.Sprintf("Queue %s %02d", reference, i), YouTubeURL: video, ChordReferenceURL: ref})
			if err != nil {
				t.Fatal(err)
			}
			if err := actions.RecordYouTubeSnapshot(ctx, id, actions.YouTubeSnapshotInput{YouTubeURL: video, ViewsDisplay: fmt.Sprint(100 - i), CapturedOn: "2026-12-08"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, reference := range []string{"with", "without"} {
		path := "/admin/backlog?q=Queue&stage=pending&sort=views&chord_reference=" + reference
		c.ActingAs(&u).Get(path).AssertOK().AssertViewHas("Total", 26).AssertSee("Queue " + reference + " 00").AssertDontSee("Queue " + reference + " 25").AssertSeeHTML(`href="/admin/backlog?chord_reference=` + reference + `&amp;page=2&amp;q=Queue&amp;sort=views&amp;stage=pending"`)
		c.ActingAs(&u).Get(path + "&page=2").AssertOK().AssertSee("Queue " + reference + " 25").AssertDontSee("Queue " + reference + " 00").AssertSeeHTML(`href="/admin/backlog?chord_reference=` + reference + `&amp;page=1&amp;q=Queue&amp;sort=views&amp;stage=pending"`)
	}
}

func TestBacklogChordReferenceFilterRequiresAdminAndRejectsInvalidValues(t *testing.T) {
	c := tests.New(t)
	path := "/admin/backlog?chord_reference=with"
	c.Get(path).AssertRedirect("/admin/login")
	u := c.Create(factories.User)
	c.ActingAs(&u).Get(path).AssertForbidden()
	u = adminUser(c)
	for _, value := range []string{"invalid", "WITH", "with,without"} {
		c.ActingAs(&u).Get("/admin/backlog?chord_reference=" + url.QueryEscape(value)).AssertStatus(400)
	}
}

func TestBacklogEscapesNamesAndAllocatesDistinctSlugs(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	f := backlogForm()
	f.Set("artist", `<script>alert(1)</script>`)
	f.Set("title", `<img src=x onerror=alert(1)>`)
	c.ActingAs(&u).Post("/admin/backlog", f).AssertValid()
	c.ActingAs(&u).Get("/admin/backlog").AssertDontSeeHTML(`<script>alert(1)</script>`).AssertDontSeeHTML(`<img src=x onerror=alert(1)>`).AssertSeeHTML(`&lt;script&gt;`)
	f.Set("artist", "Cafe")
	f.Set("title", "First Idea")
	c.ActingAs(&u).Post("/admin/backlog", f).AssertValid()
	f.Set("artist", "Café")
	c.ActingAs(&u).Post("/admin/backlog", f).AssertValid()
	c.AssertDatabaseHas("artists", db.Values{"name": "Cafe", "slug": "cafe"})
	c.AssertDatabaseHas("artists", db.Values{"name": "Café", "slug": "cafe-2"})
	c.AssertDatabaseCount("songs", 3)
}

func TestPublishingNeedsAnActualChordNotJustSectionLabels(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	f := adminSongForm(artist)
	f.Set("status", "published")
	for _, chart := range []string{"{comment: Intro}", "Lyrics later", "[Chorus]Placeholder", "{comment: [C]}"} {
		f.Set("chordpro", chart)
		c.ActingAs(&u).Post("/admin/songs", f).AssertInvalid("chordpro")
	}
	c.AssertDatabaseCount("songs", 8)
}

func TestYouTubeLinksCanonicalizeOnlyRealVideoURLs(t *testing.T) {
	valid := []string{"https://youtu.be/AbC_dE-f123?si=tracking#t=30", "https://www.youtube.com/watch?v=AbC_dE-f123&list=playlist&t=10", "https://m.youtube.com/shorts/AbC_dE-f123", "https://music.youtube.com/watch?v=AbC_dE-f123", "https://youtube.com/live/AbC_dE-f123/", "https://www.youtube.com/embed/AbC_dE-f123"}
	for _, raw := range valid {
		got, err := actions.CanonicalYouTubeURL(raw)
		if err != nil || got != "https://www.youtube.com/watch?v=AbC_dE-f123" {
			t.Fatalf("%q: %q, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"javascript:alert(1)", "http://youtu.be/AbC_dE-f123", "https://youtube.com.evil.invalid/watch?v=AbC_dE-f123", "https://youtube.com@evil.invalid/watch?v=AbC_dE-f123", "https://user@youtube.com/watch?v=AbC_dE-f123", "https://youtube.com:443/watch?v=AbC_dE-f123", "https://youtube.com/playlist?list=AbC_dE-f123", "https://youtube.com/@artist", "https://youtu.be/short", "https://youtube.com/watch?v=AbC_dE-f123&v=Another0001", "https://127.0.0.1/watch?v=AbC_dE-f123", "https://youtube.com/watch?v=AbC_dE-f123&bad=%zz"} {
		if _, err := actions.CanonicalYouTubeURL(raw); err == nil {
			t.Fatalf("unsafe or non-video URL accepted: %q", raw)
		}
	}
}

func TestBacklogDuplicateEditIsRejectedWithoutLosingEitherDraft(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	f := backlogForm()
	c.ActingAs(&u).Post("/admin/backlog", f).AssertValid()
	f.Set("title", "Another Future Song")
	c.ActingAs(&u).Post("/admin/backlog", f).AssertValid()
	s, err := db.SelectOne[admin.SongRow](c.Context(), "select * from songs where title=?", f.Get("title"))
	if err != nil {
		t.Fatal(err)
	}
	edit := url.Values{"language": {"Inggris"}, "title": {"A Future Song"}, "artist_id": {fmt.Sprint(s.ArtistID)}, "slug": {s.Slug}, "status": {"draft"}, "revision": {"1"}, "youtube_url": {s.YouTubeURL}}
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), edit).AssertInvalid("youtube_url")
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "title": "Another Future Song", "revision": 1})
	c.AssertDatabaseCount("songs", 2)
	edit.Set("title", s.Title)
	edit.Set("youtube_url", "https://example.invalid/not-youtube")
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), edit).AssertInvalid("youtube_url")
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "youtube_url": s.YouTubeURL, "revision": 1})
}

func TestBacklogRejectsCrossSiteWrites(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	c.ActingAs(&u).WithHeader("Sec-Fetch-Site", "cross-site").Post("/admin/backlog", backlogForm()).AssertStatus(419)
	c.AssertDatabaseCount("songs", 0)
	c.AssertDatabaseCount("artists", 0)
}
