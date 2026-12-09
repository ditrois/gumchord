package feature_test

import (
	"app/actions"
	"app/tests"
	"fmt"
	"go.laravel.com/db"
	"testing"
)

func TestLanguageIsRequiredForDraftsPublishingAndBacklog(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	id := artistID(t, c)
	for _, status := range []string{"draft", "published"} {
		for _, language := range []string{"", "Klingon"} {
			form := adminSongForm(id)
			form.Set("status", status)
			form.Set("language", language)
			c.ActingAs(&u).Post("/admin/songs", form).AssertInvalid("language")
		}
	}
	c.AssertDatabaseCount("songs", 8)
	form := adminSongForm(id)
	c.ActingAs(&u).Post("/admin/songs", form).AssertValid()
	s, err := db.SelectOne[struct {
		ID       int64
		Revision int
	}](c.Context(), "select id,revision from songs where slug='new-studio-song'")
	if err != nil {
		t.Fatal(err)
	}
	form.Set("revision", fmt.Sprint(s.Revision))
	form.Set("language", "")
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), form).AssertInvalid("language")
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "language": "Inggris", "revision": s.Revision})
	for _, language := range []string{"", "Klingon"} {
		intake := backlogForm()
		intake.Set("language", language)
		c.ActingAs(&u).Post("/admin/backlog", intake).AssertInvalid("language")
	}
	c.AssertDatabaseCount("songs", 9)
}

func TestInvalidLanguageImportIsAtomic(t *testing.T) {
	c := tests.New(t)
	for _, language := range []string{"", "Klingon"} {
		invalid := song("invalid-language")
		invalid.Language = language
		if err := actions.ImportSongs(c.Context(), []actions.SongInput{song("valid-language"), invalid}); err == nil {
			t.Fatal("invalid language accepted")
		}
		c.AssertDatabaseCount("songs", 0)
		c.AssertDatabaseCount("artists", 0)
	}
}
