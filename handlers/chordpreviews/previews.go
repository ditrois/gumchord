package chordpreviews

import (
	"app/support/chords"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"strings"
)

type Preview struct {
	Title    string `json:"title"`
	Chordpro string `json:"chordpro"`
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
	return web.View("admin.preview", struct {
		Title string
		Lines []chords.Line
	}{f.Title, lines})
}
