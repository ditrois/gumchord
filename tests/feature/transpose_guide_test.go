package feature_test

import (
	"app/actions"
	"app/tests"
	"strings"
	"testing"

	"go.laravel.com/db"
)

func TestTransposeGuideKeepsTheToolFirstAndLinksToPracticeNotes(t *testing.T) {
	c := tests.New(t)
	res := c.Get("/tools/transpose?utm_source=test").AssertOK().AssertHeaderMissing("X-Robots-Tag").
		AssertSeeHTML(`rel="canonical" href="http://localhost:8510/tools/transpose"`).
		AssertSeeHTML(`id="transpose-input"`).AssertSeeHTML(`id="transpose-result" tabindex="0"`).
		AssertSeeHTML(`id="tool-offset" aria-live="polite"`).
		AssertSeeHTML(`aria-label="Turunkan satu semitone"`).AssertSeeHTML(`aria-label="Naikkan satu semitone"`).
		AssertSee("Reset nada").AssertSee("kualitas akor").AssertSee("Lirik tetap sama").
		AssertSee("C dengan capo 4 berbunyi E").AssertSee("bukan hasil pengukuran nada rekaman")
	tool, guide := strings.Index(res.Body, `id="transpose-result"`), strings.Index(res.Body, `id="panduan-transpose"`)
	if tool < 0 || guide <= tool {
		t.Fatal("the working tool must precede its explanatory guide")
	}
	for _, slug := range []string{"bagus-wirata-batur-kintamani", "aa-raka-sidan-kuangan-bayuhan"} {
		res.AssertSeeHTML(`href="/chord/` + slug + `#catatan-bermain"`)
	}
}

func TestCapoExamplesLinkBackWithoutChangingOrUnescapingSongNotes(t *testing.T) {
	c := tests.New(t)
	notes := `Original practice notes with capo. <script>alert(1)</script>`
	for _, slug := range []string{"bagus-wirata-batur-kintamani", "aa-raka-sidan-kuangan-bayuhan", "other-practice-song"} {
		s := song(slug)
		if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(c.Context(), "update songs set playing_notes=? where slug=?", notes, slug); err != nil {
			t.Fatal(err)
		}
		res := c.Get("/chord/" + slug).AssertOK().AssertSeeHTML(`id="catatan-bermain"`).
			AssertSee("Original practice notes with capo.").AssertSeeHTML("&lt;script&gt;").AssertDontSeeHTML("<script>alert(1)</script>")
		if slug == "other-practice-song" {
			res.AssertDontSeeHTML(`href="/tools/transpose#panduan-transpose"`)
		} else {
			res.AssertSeeHTML(`href="/tools/transpose#panduan-transpose"`)
		}
		c.AssertDatabaseHas("songs", db.Values{"slug": slug, "playing_notes": notes, "status": "published"})
	}
	if _, err := db.Exec(c.Context(), "update songs set status='draft' where slug=?", "bagus-wirata-batur-kintamani"); err != nil {
		t.Fatal(err)
	}
	c.Get("/chord/bagus-wirata-batur-kintamani").AssertNotFound().AssertDontSee(notes)
}

func TestBaturArrangementOptionsMatchThePublishedBaseChart(t *testing.T) {
	c := tests.New(t)
	const slug = "bagus-wirata-batur-kintamani"
	batur := song(slug)
	batur.Key = "E"
	batur.Chordpro = "{comment: Versi E — tanpa capo}\n{comment: Akor: E, G#m, A}\n{comment: Intro}\n[E][G#m][A][B][F#m][C#m]\n{comment: Capo pilihan pada bagian akhir}"
	other := song("another-e-chart")
	other.Key = "E"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{batur, other}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set alternate_capo=4 where slug=?", slug); err != nil {
		t.Fatal(err)
	}
	c.Get("/chord/" + slug).AssertOK().
		AssertSeeHTML(`id="pilihan-aransemen"`).
		AssertSeeHTML(`<div class="chart-setup"><strong>Catatan bagan awal</strong><p>Versi E — tanpa capo</p><p>Akor: E, G#m, A</p>`).
		AssertSeeHTML(`href="#bagian-lagu-1">Intro</a>`).
		AssertSeeHTML(`href="#bagian-lagu-2">Capo pilihan pada bagian akhir</a>`).
		AssertDontSeeHTML(`>Versi E — tanpa capo</a>`).
		AssertSee("Bentuk E tanpa capo").AssertSeeHTML("<code>E G#m A B F#m C#m</code>").
		AssertSee("Bentuk C dengan capo 4").AssertSeeHTML("<code>C Em F G Dm Am</code>").
		AssertSee("Kedua pilihan berbunyi di E dengan stem standar.").
		AssertSeeHTML(`rel="canonical" href="http://localhost:8510/chord/` + slug + `"`)
	c.Get("/chord/another-e-chart").AssertOK().AssertDontSee("Pilihan aransemen")
	if _, err := db.Exec(c.Context(), "update songs set capo=4 where slug=?", slug); err != nil {
		t.Fatal(err)
	}
	c.Get("/chord/" + slug).AssertOK().AssertDontSee("Pilihan aransemen")
}

func TestSingingKeyGuideIsLinkedFromTheSongReader(t *testing.T) {
	c := tests.New(t)
	c.Seed("demo")
	c.Get("/chord/pulang-pelan-pelan").AssertOK().
		AssertSeeHTML(`href="/tools/transpose#sesuaikan-dengan-suara">Sesuaikan dengan suara</a>`)
	res := c.Get("/tools/transpose").AssertOK().
		AssertSeeHTML(`href="#sesuaikan-dengan-suara">Sesuaikan dengan suara</a>`).
		AssertSeeHTML(`id="sesuaikan-dengan-suara" aria-labelledby="singing-key-title"`).
		AssertSeeHTML(`href="#transpose-input">Coba pada tool transpose</a>`)
	tool := strings.Index(res.Body, `id="transpose-input"`)
	guide := strings.Index(res.Body, `id="sesuaikan-dengan-suara"`)
	if tool < 0 || guide <= tool {
		t.Fatal("the transpose tool must remain above the singing key guide")
	}
}
