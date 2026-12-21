//go:build linux || darwin

package feature_test

import (
	"app/actions"
	"app/services"
	"app/support/writers"
	"app/tests"
	"errors"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func productionMutex(t *testing.T, c *laraveltest.Client) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "publication.lock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	services.From(c.Context()).Writers.Path = path
	services.From(c.Context()).Writers.Required = true
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestWriterCoordinationBlocksManualPublishingButAllowsReaders(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	form := adminSongForm(artistID(t, c))
	form.Set("status", "published")
	lock := productionMutex(t, c)
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Post("/admin/songs", form).AssertStatus(503).AssertHeader("Retry-After", "5")
	c.AssertDatabaseMissing("songs", db.Values{"slug": "new-studio-song"})
	c.NewBrowser().Get("/sitemap.xml").AssertOK()
	c.NewBrowser().Get("/robots.txt").AssertOK()
	c.NewBrowser().GetJSON("/api/v1/songs").AssertOK()
	unix.Flock(int(lock.Fd()), unix.LOCK_UN)
	c.ActingAs(&u).Post("/admin/songs", form).AssertValid().AssertSessionHas("status", "Lagu diterbitkan.")
	c.AssertDatabaseHas("songs", db.Values{"slug": "new-studio-song", "status": "published"})
	c.NewBrowser().Get("/chord/new-studio-song").AssertOK()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal("HTTP writer retained mutex after response")
	}
}

func TestWriterCoordinationBlocksDirectCLIAndPublicationActions(t *testing.T) {
	c := publicationFixture(t, 1)
	savedPublicationPlan(t, c)
	duePublications(t, c)
	lock := productionMutex(t, c)
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"charts:sync", "publication:tick --apply", "publication:plan --apply", "publication:state --pause", "writer:check"} {
		c.Command(command).AssertFailed().AssertErrorOutputContains("writes temporarily unavailable")
	}
	if _, err := actions.RunPublication(c.Context()); !errors.Is(err, writers.ErrBusy) {
		t.Fatal(err)
	}
	if err := actions.ReplaceChart(c.Context(), chartSnapshot(0)); !errors.Is(err, writers.ErrBusy) {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("songs", db.Values{"slug": "schedule-0", "status": "ready"})
	c.AssertDatabaseCount("chart_entries", 0)
	unix.Flock(int(lock.Fd()), unix.LOCK_UN)
	c.Command("writer:check").AssertSuccessful().AssertOutputContains("writer coordination verified")
	c.Command("publication:tick --apply").AssertSuccessful()
	c.AssertDatabaseHas("songs", db.Values{"slug": "schedule-0", "status": "published"})
	if err := actions.ReplaceChart(c.Context(), chartSnapshot(0)); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("chart_entries", 100)
}

func TestStaleDeploymentHoldKeepsWritesDisabledAfterMutexIsFree(t *testing.T) {
	c := tests.New(t)
	productionMutex(t, c)
	hold := filepath.Join(filepath.Dir(services.From(c.Context()).Writers.Path), "deployment-maintenance.json")
	if err := os.WriteFile(hold, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.Command("publication:state --enable").AssertFailed()
	c.PostJSON("/admin/songs", map[string]any{}).AssertStatus(503)
	c.AssertDatabaseHas("publication_settings", db.Values{"enabled": false})
	if _, err := os.Stat(hold); err != nil {
		t.Fatal("writer removed deployment recovery hold")
	}
}
