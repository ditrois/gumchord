package chordpreviews

import (
	"app/actions"
	"app/handlers/admin"
	"app/models"
	"app/support/chords"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"strings"
)

type Preview struct {
	Title      string `json:"title"`
	Chordpro   string `json:"chordpro"`
	MusicalKey string `json:"musical_key"`
	Capo       int    `json:"capo"`
	models.SongGuidance
}

func (f *Preview) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Title, rule.Max(200)), rule.Field(&f.Chordpro, rule.Max(100000)))
}
func Store(r *web.Request) *web.Response {
	f, err := r.Validate[Preview]()
	if err != nil {
		return web.Fail(err)
	}
	lines := []chords.Line{}
	if strings.TrimSpace(f.Chordpro) != "" {
		lines = chords.Parse(f.Chordpro)
	}
	guidance, err := actions.PrepareSongGuidance(f.SongGuidance, f.MusicalKey, f.Capo)
	if err != nil {
		return admin.SaveError(err)
	}
	return web.View("admin.preview", struct {
		Title        string
		Lines        []chords.Line
		Arrangement  *models.SongArrangement
		ListeningCue *models.SongListeningCue
	}{f.Title, lines, guidance.Arrangement(f.MusicalKey, f.Capo, lines), guidance.ListeningCue()})
}
