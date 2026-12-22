package feature_test

import (
	"app/actions"
	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
	"encoding/json"
	"fmt"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func rawQueueFixture(t *testing.T, n int) (*laraveltest.Client, models.User, []int64) {
	t.Helper()
	c := tests.New(t)
	c.TravelTo(time.Date(2026, 12, 8, 9, 0, 0, 0, actions.PublicationZone))
	u := adminUser(c)
	ctx := auth.WithUser(c.Context(), &u)
	ids := []int64{}
	for i := range n {
		id, _, err := actions.AddBacklogSong(ctx, actions.BacklogInput{Language: "Inggris", Artist: "Original Test Artist", Title: fmt.Sprintf("Original queue %02d", i), YouTubeURL: fmt.Sprintf("https://youtu.be/Video%06d", i)})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return c, u, ids
}

func TestManualChordPageIsPrivateLimitedAndSubmissionsDoNotPublish(t *testing.T) {
	c, u, ids := rawQueueFixture(t, 4)
	c.NewBrowser().Get("/tugas-buat-chord").AssertRedirect("/admin/login").AssertHeaderContains("Cache-Control", "no-store")
	visitor := c.Create(factories.User)
	c.ActingAs(&visitor).Get("/tugas-buat-chord").AssertForbidden()
	contributor := c.Create(factories.User, func(u *models.User) { u.CanSubmitChords = true })
	if _, err := db.Exec(c.Context(), "update songs set chord_reference_url='https://chordtela.com/test.html' where id=?", ids[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set chordpro='[C]Original fixture' where id=?", ids[2]); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&contributor).Get("/tugas-buat-chord").AssertOK().AssertSee("Original queue 00").AssertSeeHTML(`data-chord-task-autosave`).AssertSeeHTML(`data-autosave-user="`+fmt.Sprint(contributor.ID)+`"`).AssertSeeHTML(`data-autosave-song="`+fmt.Sprint(ids[0])+`"`).AssertSeeHTML(`data-autosave-revision="1"`).AssertSee("Urungkan").AssertSee("Ulangi").AssertSee("Pulihkan draf lokal").AssertDontSee("Original queue 01").AssertDontSee("Original queue 02").AssertHeaderContains("Cache-Control", "no-store").AssertHeader("X-Robots-Tag", "noindex, nofollow")
	c.ActingAs(&contributor).Get("/admin/songs").AssertForbidden()
	body := "  C    G\nOriginal practice words\n<script>alert('fixture')</script>\n"
	f := url.Values{"revision": {"1"}, "raw_chords": {body}}
	c.ActingAs(&contributor).WithHeader("Sec-Fetch-Site", "cross-site").Post(fmt.Sprintf("/tugas-buat-chord/%d", ids[0]), f).AssertStatus(419)
	c.ActingAs(&contributor).Post(fmt.Sprintf("/tugas-buat-chord/%d", ids[0]), f).AssertValid().AssertRedirect("/tugas-buat-chord")
	c.AssertDatabaseHas("raw_chords", db.Values{"song_id": ids[0], "body": body, "origin": "manual", "submitted_by": contributor.ID})
	c.AssertDatabaseHas("songs", db.Values{"id": ids[0], "status": "draft", "chordpro": "", "revision": 2})
	c.ActingAs(&contributor).Post(fmt.Sprintf("/tugas-buat-chord/%d", ids[0]), f).AssertInvalid("revision")
	c.AssertDatabaseCount("raw_chords", 1)
	c.ActingAs(&u).Get(fmt.Sprintf("/admin/chord-review/%d", ids[0])).AssertOK().AssertSee("Original practice words").AssertDontSeeHTML("<script>alert('fixture')</script>").AssertSeeHTML("&lt;script&gt;")
	for _, path := range []string{"/", "/api/v1/songs", "/sitemap.xml"} {
		c.NewBrowser().Get(path).AssertOK().AssertDontSee("Original practice words").AssertDontSee("raw_chords")
	}
}

func TestRawReferenceImportGuardsDriftAndRequiresReviewBeforeReady(t *testing.T) {
	c, u, ids := rawQueueFixture(t, 1)
	ref := "https://chordtela.com/test-song.html"
	if _, err := db.Exec(c.Context(), "update songs set chord_reference_url=? where id=?", ref, ids[0]); err != nil {
		t.Fatal(err)
	}
	services.From(c.Context()).ChordHTTP = &http.Client{Transport: chartTransport(func(r *http.Request) (*http.Response, error) {
		body := "User-agent: *\nDisallow:\n"
		if r.URL.Path != "/robots.txt" {
			body = "<title>Original Test Artist - Original queue 00</title><pre>C  G\nOriginal fixture line</pre>"
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/html"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	rows, err := actions.ChordImportCandidates(c.Context(), 20)
	if err != nil || len(rows) != 1 {
		t.Fatalf("%+v %v", rows, err)
	}
	if _, err := actions.ImportChordReference(c.Context(), rows[0], ""); err == nil {
		t.Fatal("missing permission accepted")
	}
	rawID, err := actions.ImportChordReference(c.Context(), rows[0], "Owner confirmed all songs on 8 Dec 2026")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.ImportChordReference(c.Context(), rows[0], "Owner confirmed all songs"); err == nil {
		t.Fatal("stale import overwrote existing material")
	}
	c.AssertDatabaseCount("raw_chords", 1)
	f := adminSongForm(0)
	s, err := db.SelectOne[struct {
		ArtistID int64
		Slug     string
	}](c.Context(), "select artist_id,slug from songs where id=?", ids[0])
	if err != nil {
		t.Fatal(err)
	}
	f.Set("artist_id", fmt.Sprint(s.ArtistID))
	f.Set("title", "Original queue 00")
	f.Set("slug", s.Slug)
	f.Set("chord_reference_url", ref)
	f.Set("revision", "2")
	f.Set("status", "ready")
	f.Set("summary", fullSongSummary)
	f.Set("background", fullSongStory)
	f.Set("playing_notes", fullPracticeNotes)
	f.Set("credits", "Original test author.")
	f.Set("source_url", "https://example.com/original-test-song")
	path := fmt.Sprintf("/admin/songs/%d", ids[0])
	c.ActingAs(&u).Post(path, f).AssertInvalid("chordpro")
	f.Set("status", "draft")
	c.ActingAs(&u).Post(path, f).AssertValid()
	if err := actions.ReviewRawChord(auth.WithUser(c.Context(), &u), ids[0], rawID, 3); err != nil {
		t.Fatal(err)
	}
	f.Set("revision", "3")
	f.Set("status", "ready")
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"id": ids[0], "status": "ready"})
	c.NewBrowser().Get("/chord/" + s.Slug).AssertNotFound()
}

func githubTaskFake(t *testing.T, c *laraveltest.Client, issues *[]map[string]any, posts *int, uncertain bool) {
	t.Helper()
	services.From(c.Context()).GitHubToken = "test-token"
	var mu sync.Mutex
	services.From(c.Context()).HTTP = &http.Client{Transport: chartTransport(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Host != "api.github.com" {
			t.Fatal("unexpected host")
		}
		var response any = map[string]any{}
		if r.URL.Path != "/repositories/1485844407" && !strings.HasPrefix(r.URL.Path, "/repositories/1485844407/") {
			t.Fatal("task request did not use the immutable private repository ID")
		}
		if r.Method == "GET" && r.URL.Path == "/repositories/1485844407" {
			response = map[string]any{"id": 1485844407, "name": "gumchord", "full_name": "ditrois/gumchord", "private": true, "archived": false, "owner": map[string]string{"login": "ditrois"}}
		}
		if r.Method == "GET" && strings.Contains(r.URL.Path, "/labels/") {
			response = map[string]string{"name": "AI task"}
		}
		if r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/issues") {
			response = *issues
		}
		if r.Method == "POST" {
			*posts++
			payload := map[string]any{}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			payload["number"] = 100 + *posts
			payload["state"] = "open"
			assignee := payload["assignees"].([]any)[0].(string)
			payload["assignees"] = []map[string]string{{"login": assignee}}
			if _, ok := payload["labels"]; ok {
				payload["labels"] = []map[string]string{{"name": "AI task"}}
			}
			*issues = append(*issues, payload)
			response = payload
			if uncertain {
				return nil, fmt.Errorf("simulated lost POST response")
			}
		}
		b, _ := json.Marshal(response)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})}
}

func TestChordTasksOneDailyBatchPreviousOpenAndUncertainPostRecovery(t *testing.T) {
	c, _, _ := rawQueueFixture(t, 12)
	issues := []map[string]any{}
	posts := 0
	githubTaskFake(t, c, &issues, &posts, true)
	if _, err := actions.SyncChordTask(c.Context(), "prema", false); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("chord_tasks", 0)
	if _, err := actions.SyncChordTask(c.Context(), "prema", true); err == nil {
		t.Fatal("uncertain POST counted as success")
	}
	c.AssertDatabaseCount("chord_task_songs", 5)
	if _, err := actions.SyncChordTask(c.Context(), "prema", true); err != nil {
		t.Fatal(err)
	}
	if posts != 1 {
		t.Fatal("reposted an uncertain issue")
	}
	c.Travel(24 * time.Hour)
	if _, err := actions.SyncChordTask(c.Context(), "prema", true); err != nil {
		t.Fatal(err)
	}
	if posts != 1 {
		t.Fatal("created while previous task open")
	}
	issues[0]["state"] = "closed"
	githubTaskFake(t, c, &issues, &posts, false)
	if _, err := actions.SyncChordTask(c.Context(), "prema", true); err != nil {
		t.Fatal(err)
	}
	if posts != 2 {
		t.Fatal("missing next daily batch")
	}
	if _, err := actions.SyncChordTask(c.Context(), "prema", true); err != nil {
		t.Fatal(err)
	}
	if posts != 2 {
		t.Fatal("second issue same day")
	}
}

func TestJyoHandoffUsesExactRawIDsAndNeverSendsRawLyricsToGitHub(t *testing.T) {
	c, u, ids := rawQueueFixture(t, 1)
	rawID, err := actions.SubmitRawChord(auth.WithUser(c.Context(), &u), ids[0], actions.RawChordInput{Revision: 1, Body: "C G\nPrivate original fixture lyric"})
	if err != nil {
		t.Fatal(err)
	}
	issues := []map[string]any{}
	posts := 0
	githubTaskFake(t, c, &issues, &posts, false)
	if _, err := actions.SyncChordTask(c.Context(), "jyo", true); err != nil {
		t.Fatal(err)
	}
	if posts != 1 || !strings.Contains(issues[0]["body"].(string), fmt.Sprintf("raw #%d", rawID)) || strings.Contains(issues[0]["body"].(string), "Private original fixture lyric") {
		t.Fatal("incorrect handoff or raw content leak")
	}
	c.AssertDatabaseHas("chord_task_songs", db.Values{"song_id": ids[0], "raw_id": rawID})
}

func TestChordTaskConcurrentDispatchClaimsOnlyOnePOST(t *testing.T) {
	c, _, _ := rawQueueFixture(t, 6)
	issues := []map[string]any{}
	posts := 0
	githubTaskFake(t, c, &issues, &posts, false)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { _, _ = actions.SyncChordTask(db.Concurrent(c.Context()), "prema", true) })
	}
	wg.Wait()
	if posts != 1 {
		t.Fatalf("concurrent dispatch posted %d issues", posts)
	}
	c.AssertDatabaseCount("chord_tasks", 1)
	c.AssertDatabaseCount("chord_task_songs", 5)
}

func TestEmptyChordQueuesNeverCreateIssuesOrReservations(t *testing.T) {
	c, _, _ := rawQueueFixture(t, 0)
	issues := []map[string]any{}
	posts := 0
	githubTaskFake(t, c, &issues, &posts, false)
	for _, kind := range []string{"prema", "jyo"} {
		if _, err := actions.SyncChordTask(c.Context(), kind, true); err != nil {
			t.Fatal(err)
		}
	}
	if posts != 0 {
		t.Fatal("empty issue created")
	}
	c.AssertDatabaseCount("chord_tasks", 0)
}

func TestReviewedRawDraftStaysInReviewQueueUntilReady(t *testing.T) {
	c, u, ids := rawQueueFixture(t, 1)
	ctx := auth.WithUser(c.Context(), &u)
	rawID, err := actions.SubmitRawChord(ctx, ids[0], actions.RawChordInput{Revision: 1, Body: "C G\nOriginal fixture words"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "update songs set chordpro='[C]Original fixture [G]words' where id=?", ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := actions.ReviewRawChord(ctx, ids[0], rawID, 2); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Get("/admin/chord-review").AssertOK().AssertSee("Original queue 00").AssertSee("Bagan sudah diperiksa")
}

func TestRawImportSourceCorrectionAppendsHistoryAndLeavesExistingChartAlone(t *testing.T) {
	c, _, ids := rawQueueFixture(t, 1)
	if _, err := db.Exec(c.Context(), "update songs set chord_reference_url='https://chordtela.com/first.html' where id=?", ids[0]); err != nil {
		t.Fatal(err)
	}
	services.From(c.Context()).ChordHTTP = &http.Client{Transport: chartTransport(func(r *http.Request) (*http.Response, error) {
		body := "User-agent: *\nDisallow:\n"
		if r.URL.Path != "/robots.txt" {
			body = "<title>Original Test Artist Original queue 00</title><pre>C G\nOriginal fixture</pre>"
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/html"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	rows, err := actions.ChordImportCandidates(c.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	first, err := actions.ImportChordReference(c.Context(), rows[0], "Owner permission all songs")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set chord_reference_url='https://chordtela.com/corrected.html',revision=revision+1 where id=?", ids[0]); err != nil {
		t.Fatal(err)
	}
	rows, err = actions.ChordImportCandidates(c.Context(), 1)
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	second, err := actions.ImportChordReference(c.Context(), rows[0], "Owner permission all songs")
	if err != nil || second == first {
		t.Fatal(second, err)
	}
	c.AssertDatabaseCount("raw_chords", 2)
	c.AssertDatabaseHas("raw_chords", db.Values{"id": first, "source_url": "https://chordtela.com/first.html"})
	if _, err := db.Exec(c.Context(), "update songs set chordpro='[C]Existing converted chart' where id=?", ids[0]); err != nil {
		t.Fatal(err)
	}
	rows, err = actions.ChordImportCandidates(c.Context(), 1)
	if err != nil || len(rows) != 0 {
		t.Fatal("existing chart offered for overwrite", rows, err)
	}
}

func TestChordContributorLoginGrantsNoAdminAndRejectsBlankRawInput(t *testing.T) {
	c, _, ids := rawQueueFixture(t, 1)
	u := c.Create(factories.User, func(u *models.User) { u.CanSubmitChords = true })
	c.NewBrowser().Post("/admin/login", url.Values{"email": {u.Email}, "password": {"password"}}).AssertRedirect("/tugas-buat-chord")
	c.ActingAs(&u).Get("/tugas-buat-chord").AssertOK().AssertDontSeeHTML(`href="/admin/reports"`)
	c.ActingAs(&u).Get("/admin/chord-review").AssertForbidden()
	c.ActingAs(&u).Post(fmt.Sprintf("/tugas-buat-chord/%d", ids[0]), url.Values{"revision": {"1"}, "raw_chords": {" \n "}}).AssertInvalid("raw_chords")
	c.AssertDatabaseCount("raw_chords", 0)
}

func TestChordTaskAcceptsReferenceOrRawMaterialAndKeepsSongsPrivate(t *testing.T) {
	c, _, ids := rawQueueFixture(t, 3)
	contributor := c.Create(factories.User, func(u *models.User) { u.CanSubmitChords = true })
	ref := "https://chordtela.com/original-test-song.html"
	c.ActingAs(&contributor).Get("/tugas-buat-chord").AssertOK().
		AssertSee("URL referensi chord (opsional)").AssertSee("Chord dan lirik mentah (opsional)")

	c.ActingAs(&contributor).Post(fmt.Sprintf("/tugas-buat-chord/%d", ids[0]), url.Values{"revision": {"1"}, "reference_url": {ref}}).AssertValid().AssertRedirect("/tugas-buat-chord")
	c.AssertDatabaseHas("songs", db.Values{"id": ids[0], "chord_reference_url": ref, "revision": 2, "status": "draft", "chordpro": ""})
	c.AssertDatabaseCount("raw_chords", 0)
	c.ActingAs(&contributor).Get("/tugas-buat-chord").AssertOK().AssertDontSee("Original queue 00").AssertSee("Original queue 01")

	body := "[C]Original practice words"
	c.ActingAs(&contributor).Post(fmt.Sprintf("/tugas-buat-chord/%d", ids[1]), url.Values{"revision": {"1"}, "reference_url": {ref}, "raw_chords": {body}}).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"id": ids[1], "chord_reference_url": ref, "revision": 2, "status": "draft", "chordpro": ""})
	c.AssertDatabaseHas("raw_chords", db.Values{"song_id": ids[1], "body": body, "source_url": ref, "origin": "manual", "submitted_by": contributor.ID})
	c.ActingAs(&contributor).Post(fmt.Sprintf("/tugas-buat-chord/%d", ids[2]), url.Values{"revision": {"1"}}).AssertInvalid("raw_chords")
	c.AssertDatabaseCount("raw_chords", 1)
}

func TestChordTaskSoftDismissCanBeRestoredWithoutDeletingSongHistory(t *testing.T) {
	c, _, ids := rawQueueFixture(t, 2)
	contributor := c.Create(factories.User, func(u *models.User) { u.CanSubmitChords = true })
	c.ActingAs(&contributor).Post(fmt.Sprintf("/tugas-buat-chord/%d/dismiss", ids[0]), url.Values{"revision": {"1"}}).AssertValid().AssertRedirect("/tugas-buat-chord")
	c.AssertDatabaseHas("chord_task_dismissals", db.Values{"song_id": ids[0], "dismissed_by": contributor.ID, "restored_at": 0})
	c.AssertDatabaseHas("songs", db.Values{"id": ids[0], "title": "Original queue 00", "in_backlog": true, "status": "draft"})
	c.ActingAs(&contributor).Get("/tugas-buat-chord").AssertOK().AssertDontSee("Original queue 00").AssertSee("Original queue 01")
	c.ActingAs(&contributor).Get("/tugas-buat-chord?show=deleted").AssertOK().AssertSee("Original queue 00").AssertSee("Kembalikan ke antrean")
	c.ActingAs(&contributor).Post(fmt.Sprintf("/tugas-buat-chord/%d/restore", ids[0]), url.Values{}).AssertValid().AssertRedirect("/tugas-buat-chord?show=deleted")
	c.AssertDatabaseHas("chord_task_dismissals", db.Values{"song_id": ids[0], "dismissed_by": contributor.ID, "restored_by": contributor.ID})
	c.ActingAs(&contributor).Get("/tugas-buat-chord").AssertOK().AssertSee("Original queue 00")
}

func TestPremaSubmissionStaysInItsExactFiveSongBatch(t *testing.T) {
	c, u, ids := rawQueueFixture(t, 6)
	issues := []map[string]any{}
	posts := 0
	githubTaskFake(t, c, &issues, &posts, false)
	if _, err := actions.SyncChordTask(c.Context(), "prema", true); err != nil {
		t.Fatal(err)
	}
	task, err := db.SelectOne[int64](c.Context(), "select id from chord_tasks where kind='prema'")
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/tugas-buat-chord?task=%d", task)
	c.ActingAs(&u).Get(path).AssertOK().AssertSee("Original queue 00").AssertDontSee("Original queue 05").AssertSeeHTML(fmt.Sprintf(`name="task_id" value="%d"`, task))
	form := url.Values{"revision": {"1"}, "raw_chords": {"C G\nOriginal fixture words"}, "task_id": {fmt.Sprint(task)}}
	c.ActingAs(&u).Post(fmt.Sprintf("/tugas-buat-chord/%d", ids[5]), form).AssertInvalid("revision")
	c.ActingAs(&u).Post(fmt.Sprintf("/tugas-buat-chord/%d", ids[0]), form).AssertValid().AssertRedirect(path)
	c.AssertDatabaseCount("raw_chords", 1)
}
