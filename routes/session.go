package routes

import (
	"app/handlers/comments"
	"app/handlers/contact"
	"app/handlers/googlelogin"
	"app/middleware"
	"go.laravel.com/config"
	framework "go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Session(route *routing.Router, cfg *config.Config) {
	route.Get("/request-chord", contact.Create)
	route.Get("/kontak", contact.Create)
	route.Post("/kontak", contact.Store).
		Limits(web.Limits{Body: 40 << 10, Fields: 12}).
		Middleware(framework.ThrottlePerMinute(3).WithLimits(rate.PerHour(10)).WithBucket("contact-reports"))
	route.Get("/auth/google", googlelogin.Create).Middleware(framework.ThrottlePerMinute(10))
	route.Get("/auth/google/callback", googlelogin.Show).Middleware(framework.ThrottlePerMinute(20))
	route.Post("/auth/logout", googlelogin.Destroy)
	route.Get("/chord/{song}/komentar", comments.Index)
	route.Post("/chord/{song}/komentar", comments.Store).Middleware(middleware.Commenter{}).Limits(web.Limits{Body: 16 << 10, Fields: 5}).Middleware(framework.ThrottlePerMinute(5).WithLimits(rate.PerHour(30)).WithBucket("comments"))
	Admin(route, cfg)
}
