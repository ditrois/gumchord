package feature_test

import (
	"app/actions"
	"app/tests"
	"testing"

	"go.laravel.com/db"
)

func TestChartKeyLabelsSeparatePracticeShapesCapoAndRecordingEvidence(t *testing.T) {
	for _, test := range []struct {
		name, shape, sound, notes string
		capo                      int
	}{
		{"practice-only", "Am", "", "Nada rekaman belum diukur; Am adalah kunci bagan latihan.", 0},
		{"capo-shapes", "C", "F", "Bentuk C dengan capo 5 berbunyi F dalam stem standar. Nada rekaman belum diverifikasi.", 5},
		{"recording-evidence-in-notes", "C", "D", "Catatan fixture karya orisinal: kunci rekaman D dikonfirmasi pada referensi versi Studio Latihan. Bagan latihan memakai bentuk C dengan capo 2.", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := tests.New(t)
			s := song("chart-key-" + test.name)
			s.Key = test.shape
			if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(c.Context(), "update songs set capo=?,playing_notes=? where slug=?", test.capo, test.notes, s.Slug); err != nil {
				t.Fatal(err)
			}
			res := c.Get("/chord/" + s.Slug).AssertOK().AssertHeaderMissing("X-Robots-Tag").
				AssertSeeHTML(`<dt>Kunci bagan awal</dt><dd>` + test.shape + `</dd>`).
				AssertSeeHTML(`aria-label="Kunci bentuk akor saat ini"`).
				AssertSeeHTML(`aria-label="Transpose bentuk akor"`).
				AssertDontSeeHTML(`id="reset-transpose"`).AssertSee(test.notes).AssertDontSeeHTML(`<dt>Nada asli</dt>`).
				AssertSeeHTML(`data-original="` + test.shape + `"`).AssertSeeHTML(`href="#catatan-bermain"`)
			if test.sound == "" {
				res.AssertDontSee("Nada bunyi awal (stem standar)")
			} else {
				res.AssertSeeHTML(`<dt>Nada bunyi awal (stem standar)</dt><dd>` + test.sound + `</dd>`).
					AssertSee("E–A–D–G–B–E").AssertSee("bukan verifikasi nada rekaman")
			}
			c.AssertDatabaseHas("songs", db.Values{"slug": s.Slug, "musical_key": test.shape, "capo": test.capo, "playing_notes": test.notes, "chordpro": s.Chordpro, "status": "published"})
		})
	}
}

func TestSongEditorDescribesChartKeyWithoutChangingItsStoredField(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	c.ActingAs(&u).Get("/admin/songs/create").AssertOK().AssertSeeHTML(`<label for="musical-key">Kunci bagan</label>`).
		AssertSeeHTML(`name="musical_key"`).AssertDontSeeHTML(`<label for="musical-key">Nada asli</label>`).
		AssertSee("Jangan isi sebagai klaim nada rekaman")
}
