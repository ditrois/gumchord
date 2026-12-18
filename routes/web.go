package routes

import (
	"app/handlers/catalogue"
	"app/handlers/releaseidentity"
	"app/handlers/trendingsongs"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"net/http"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/.well-known/gumchord-release", releaseidentity.Show)
	route.Get("/", catalogue.Index)
	route.Get("/chord", catalogue.Songs)
	route.Get("/chord/{song}", catalogue.Show)
	route.Get("/lagu/{song}", trendingsongs.Show)
	route.Get("/artis", catalogue.Artists)
	route.Get("/artis/{artist}", catalogue.Artist)
	route.Get("/tools/transpose", catalogue.Tools)
	route.Get("/tools/tuner", catalogue.Tuner)
	route.Get("/tersimpan", catalogue.Saved)
	route.Get("/tentang", catalogue.About)
	route.Get("/privasi", catalogue.Privacy)
	route.PermanentRedirect("/privacy", "/privasi")
	route.Get("/sitemap.xml", catalogue.Sitemap)
	route.Get("/robots.txt", catalogue.Robots)
	route.Fallback(func(*web.Request) *web.Response {
		return web.View("notfound", map[string]string{"Title": "Halaman tidak ditemukan — GumChord", "Description": "Cari chord dan lagu lainnya di GumChord.", "Canonical": "", "Active": ""}).WithStatus(http.StatusNotFound).WithHeader("Cache-Control", "no-store, private")
	})
}
