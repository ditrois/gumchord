package feature_test

import (
	"app/actions"
	"app/tests"
	"fmt"
	"strconv"
	"testing"

	"go.laravel.com/db"
)

func TestSongPracticeChoicesAreCuratedAndFollowPublicationState(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	source, first, second, fallback, draft := song("practice-source"), song("practice-first"), song("practice-second"), song("practice-fallback"), song("practice-draft")
	first.Title, second.Title, fallback.Title, draft.Title = "First exercise", "Second exercise", "Fallback song", "Private target"
	draft.Status = "draft"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{source, first, second, fallback, draft}); err != nil {
		t.Fatal(err)
	}
	row, err := db.SelectOne[struct{ ID, ArtistID int64 }](c.Context(), "select id,artist_id from songs where slug=?", source.Slug)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/songs/%d", row.ID)
	page := "/chord/" + source.Slug
	initial := storedSong(t, c, source.Slug)
	firstID := storedSong(t, c, first.Slug).ID
	secondID := storedSong(t, c, second.Slug).ID
	draftID := storedSong(t, c, draft.Slug).ID
	c.ActingAs(&u).Get(path + "/edit").AssertOK().
		AssertSee("Lagu latihan berikutnya").AssertSee("First exercise").AssertDontSee("Private target")
	c.NewBrowser().Get(page).AssertOK().AssertSee("Lanjut lagu ini?").AssertSee("Fallback song")
	form := adminSongForm(row.ArtistID)
	form.Set("slug", source.Slug)
	form.Set("status", "published")
	form.Set("revision", strconv.Itoa(initial.Revision))
	form.Set("practice_present", "1")
	form.Set("practice_target_1", fmt.Sprint(firstID))
	form.Set("practice_reason_1", "Try the bass run <slowly>.")
	form.Set("practice_target_2", fmt.Sprint(draftID))
	form.Set("practice_reason_2", "A contrasting cadence.")
	c.ActingAs(&u).Post(path, form).AssertInvalid("practice_target_2")
	form.Set("practice_target_2", fmt.Sprint(row.ID))
	c.ActingAs(&u).Post(path, form).AssertInvalid("practice_target_2")
	form.Set("practice_target_2", fmt.Sprint(firstID))
	c.ActingAs(&u).Post(path, form).AssertInvalid("practice_target_2")
	form.Set("practice_target_2", fmt.Sprint(secondID))
	form.Set("practice_reason_2", "")
	c.ActingAs(&u).Post(path, form).AssertInvalid("practice_reason_2")
	c.AssertDatabaseCount("song_practice_links", 0)
	form.Set("practice_reason_2", "Compare a contrasting cadence.")
	c.ActingAs(&u).Post(path, form).AssertValid()
	c.ActingAs(&u).Post(path, form).AssertInvalid("revision")
	c.ActingAs(&u).Get(path + "/edit").AssertOK().AssertSeeHTML(fmt.Sprintf(`<option value="%d" selected>`, firstID))
	c.NewBrowser().Get(page).AssertOK().AssertSee("Lagu latihan berikutnya").
		AssertSeeHTML(`href="/chord/practice-first"`).
		AssertSeeHTML(`href="/chord/practice-second"`).
		AssertSeeHTML("Try the bass run &lt;slowly&gt;.").
		AssertDontSee("Fallback song")
	if _, err := db.Exec(c.Context(), "update songs set status='draft' where id=?", firstID); err != nil {
		t.Fatal(err)
	}
	c.NewBrowser().Get(page).AssertOK().AssertSee("Compare a contrasting cadence.").
		AssertDontSee("First exercise").AssertDontSee("Try the bass run")
	form.Set("revision", strconv.Itoa(initial.Revision+1))
	c.ActingAs(&u).Post(path, form).AssertValid()
	if _, err := db.Exec(c.Context(), "delete from songs where id=?", secondID); err != nil {
		t.Fatal(err)
	}
	c.NewBrowser().Get(page).AssertOK().AssertSee("Lanjut lagu ini?").AssertSee("Fallback song").AssertDontSee("Lagu latihan berikutnya")
	form.Set("revision", strconv.Itoa(initial.Revision+2))
	for _, key := range []string{"practice_target_1", "practice_target_2", "practice_reason_1", "practice_reason_2"} {
		form.Del(key)
	}
	c.ActingAs(&u).Post(path, form).AssertValid()
	c.AssertDatabaseCount("song_practice_links", 0)
}
