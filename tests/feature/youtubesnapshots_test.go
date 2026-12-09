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
	"testing"
)

func TestYouTubeViewsParsingAndCalendarAge(t *testing.T) {
	for _, tc := range []struct {
		raw         string
		count       int64
		approximate bool
	}{{"0", 0, false}, {"34,556", 34556, false}, {"1.3M", 1300000, true}, {"4.1k", 4100, true}, {"2B", 2000000000, true}} {
		n, a, ok := actions.ParseYouTubeViews(tc.raw)
		if !ok || n != tc.count || a != tc.approximate {
			t.Fatalf("%q: %d %v %v", tc.raw, n, a, ok)
		}
	}
	for _, raw := range []string{"-1", "NaN", "1e3", "9,99", "1.5", "1000000000001", "999999999999999999999M", "<script>"} {
		if _, _, ok := actions.ParseYouTubeViews(raw); ok {
			t.Fatalf("accepted %q", raw)
		}
	}
	for _, tc := range []struct{ p, c, want string }{{"2024-02-28", "2024-03-01", "2"}, {"2026-12-07", "2026-12-07", "0"}, {"", "2026-12-07", ""}, {"2026-12-08", "2026-12-07", ""}, {"2026-02-30", "2026-12-07", ""}} {
		if got := actions.VideoAgeDays(tc.p, tc.c); got != tc.want {
			t.Fatalf("age %q %q: %q", tc.p, tc.c, got)
		}
	}
}

func TestYouTubeSnapshotsIntakeHistoryAndDataStayPrivate(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	f := backlogForm()
	f.Set("views_display", "34,556")
	f.Set("captured_on", "2020-03-01")
	f.Set("published_on", "2020-02-28")
	c.ActingAs(&u).Post("/admin/backlog", f).AssertValid()
	c.AssertDatabaseHas("youtube_snapshots", db.Values{"views": 34556, "approximate": false, "captured_on": "2020-03-01", "published_on": "2020-02-28"})
	s, err := db.SelectOne[admin.SongRow](c.Context(), "select * from songs")
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/songs/%d/youtube-snapshots", s.ID)
	c.ActingAs(&u).Get("/admin/backlog?sort=views").AssertOK().AssertSee("34,556").AssertSee("2 hari setelah unggah")
	c.ActingAs(&u).Get(path).AssertOK().AssertSee("34,556").AssertSee("2020-02-28").AssertSee("2 hari")
	snap := url.Values{"youtube_url": {s.YouTubeURL}, "views_display": {"40K"}, "captured_on": {"2020-03-02"}, "published_age": {"3d ago"}}
	c.ActingAs(&u).Post(path, snap).AssertRedirect(path).AssertValid()
	c.ActingAs(&u).Post(path, snap).AssertValid()
	c.AssertDatabaseCount("youtube_snapshots", 2)
	snap.Set("published_on", "2020-02-28")
	c.ActingAs(&u).Post(path, snap).AssertValid()
	c.AssertDatabaseCount("youtube_snapshots", 3)
	c.ActingAs(&u).Get(path).AssertSee("40K").AssertSee("34,556").AssertSee("3 hari")
	c.NewBrowser().Get(path).AssertRedirect("/admin/login")
	for _, p := range []string{"/", "/chord", "/sitemap.xml", "/api/v1/songs"} {
		c.NewBrowser().Get(p).AssertOK().AssertDontSee("34,556").AssertDontSee("40K")
	}
}

func TestYouTubeSnapshotsRejectInvalidDatesStaleVideosAndUnauthorizedWrites(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	c.ActingAs(&u).Post("/admin/backlog", backlogForm()).AssertValid()
	s, err := db.SelectOne[admin.SongRow](c.Context(), "select * from songs")
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/songs/%d/youtube-snapshots", s.ID)
	base := url.Values{"youtube_url": {s.YouTubeURL}, "views_display": {"0"}, "captured_on": {"2020-03-01"}, "published_on": {"2020-02-28"}}
	for _, tc := range []struct{ key, value string }{{"views_display", "-1"}, {"views_display", "9,99"}, {"captured_on", "2020-02-30"}, {"captured_on", "2099-01-01"}, {"published_on", "2020-03-02"}, {"published_on", "yesterday"}, {"youtube_url", "https://youtube.com.evil.test/watch?v=AbC_dE-f123"}} {
		f := url.Values{}
		for k, v := range base {
			f[k] = append([]string(nil), v...)
		}
		f.Set(tc.key, tc.value)
		c.ActingAs(&u).Post(path, f).AssertInvalid(tc.key)
	}
	f := url.Values{}
	for k, v := range base {
		f[k] = append([]string(nil), v...)
	}
	f.Set("youtube_url", "https://youtu.be/NewVideo001")
	c.ActingAs(&u).Post(path, f).AssertInvalid("revision")
	other := c.Create(factories.User)
	c.ActingAs(&other).Post(path, base).AssertForbidden()
	if err := actions.RecordYouTubeSnapshot(auth.WithUser(c.Context(), &other), s.ID, actions.YouTubeSnapshotInput{}); err == nil {
		t.Fatal("non-admin direct action allowed")
	}
	c.ActingAs(&u).WithHeader("Sec-Fetch-Site", "cross-site").Post(path, base).AssertStatus(419)
	c.AssertDatabaseCount("youtube_snapshots", 0)
	bad := backlogForm()
	bad.Set("title", "Not created")
	bad.Set("views_display", "12K")
	bad.Set("captured_on", "2020-03-01")
	bad.Set("published_on", "2020-03-02")
	c.ActingAs(&u).Post("/admin/backlog", bad).AssertInvalid("published_on")
	c.AssertDatabaseMissing("songs", db.Values{"title": "Not created"})
}

func TestYouTubeSortingUsesLatestCaptureForCurrentVideoOnly(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	ctx := auth.WithUser(c.Context(), &u)
	add := func(title, views, captured string) int64 {
		t.Helper()
		id, _, err := actions.AddBacklogSong(ctx, actions.BacklogInput{Language: "Inggris", Artist: "Test Artist", Title: title, YouTubeURL: "https://youtu.be/AbC_dE-f123", ViewsDisplay: views, CapturedOn: captured})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := add("Older high views", "12K", "2020-03-01")
	add("Newer low views", "500", "2020-03-01")
	c.ActingAs(&u).Get("/admin/backlog?sort=views").AssertOK().AssertSeeInOrder("Older high views", "Newer low views")
	if err := actions.RecordYouTubeSnapshot(ctx, first, actions.YouTubeSnapshotInput{YouTubeURL: "https://youtu.be/AbC_dE-f123", ViewsDisplay: "200", CapturedOn: "2020-03-02"}); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Get("/admin/backlog?sort=views").AssertSeeInOrder("Newer low views", "Older high views")
	if _, err := db.Exec(ctx, "update songs set youtube_url=? where id=?", "https://www.youtube.com/watch?v=NewVideo001", first); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Get("/admin/backlog?sort=views").AssertDontSee("200 views")
	c.ActingAs(&u).Get(fmt.Sprintf("/admin/songs/%d/youtube-snapshots", first)).AssertSee("12K").AssertSee("Video sebelumnya")
	c.ActingAs(&u).Get("/admin/backlog?sort=invalid").AssertStatus(400)
}
