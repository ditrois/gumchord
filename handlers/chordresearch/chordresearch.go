package chordresearch

import (
	"app/actions"
	"app/handlers/admin"
	"go.laravel.com/web"
)

func Index(r *web.Request) *web.Response {
	survey, err := actions.SurveyChordResearch(r, "", 0, 1)
	if err != nil {
		return web.Fail(err)
	}
	return web.View("admin.chordresearch", struct {
		admin.Page
		Counts map[string]int
	}{admin.Page{Title: "Survei referensi chord — GumChord", Active: "chordreviews"}, survey.Counts})
}
