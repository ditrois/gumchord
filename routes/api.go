package routes

import (
	"app/handlers/catalogue"
	"go.laravel.com/config"
	framework "go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Middleware(framework.ThrottlePerMinute(120).WithBucket("public-catalogue-api")).Group(func(r *routing.Router) {
		r.Get("/songs", catalogue.APISongs)
		r.Get("/songs/{song}", catalogue.APISong)
		r.Get("/artists", catalogue.APIArtists)
		r.Get("/artists/{artist}", catalogue.APIArtist)
	})
	route.Fallback(func(*web.Request) *web.Response { return web.Abort(404) })
}
