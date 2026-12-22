package routes

import (
	"app/handlers/catalogue"
	"app/middleware"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func API(route *routing.Router, _ *config.Config) {
	route.Middleware(&middleware.CatalogueAPI{}).Group(func(r *routing.Router) {
		r.Get("/songs", catalogue.APISongs)
		r.Get("/songs/{song}", catalogue.APISong)
		r.Get("/artists", catalogue.APIArtists)
		r.Get("/artists/{artist}", catalogue.APIArtist)
	})
	route.Fallback(func(*web.Request) *web.Response { return web.Abort(404) })
}
