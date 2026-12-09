package trendingsongs

import (
	"app/handlers/catalogue"
	"app/models"
	"go.laravel.com/config"
	"go.laravel.com/web"
	"strings"
)

func Show(r *web.Request) *web.Response {
	song, err := models.TrendingSongBySlug(r, r.PathValue("song"))
	if err != nil {
		return web.Fail(err).WithHeader("Cache-Control", "no-store")
	}
	if song.PublishedSlug != "" {
		return web.Redirect("/chord/"+song.PublishedSlug).WithHeader("Cache-Control", "no-store")
	}
	chart, err := models.Chart(r, 40)
	if err != nil {
		return web.Fail(err).WithHeader("Cache-Control", "no-store")
	}
	page := struct {
		catalogue.Page
		Trending models.TrendingSong
	}{Page: catalogue.Page{Title: song.Artist + " — " + song.Title + " | GumChord", Description: "Informasi " + song.Title + " dari " + song.Artist + " dalam daftar lagu trending GumChord. Chord belum tersedia.", Canonical: strings.TrimRight(config.From(r).App.URL, "/") + r.URL.EscapedPath(), Active: "songs", Chart: chart}, Trending: song}
	return web.View("trending", page).WithHeader("X-Robots-Tag", "noindex, follow").WithHeader("Cache-Control", "no-store").WithHeader("X-Content-Type-Options", "nosniff")
}
