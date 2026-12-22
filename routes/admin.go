package routes

import (
	"app/handlers/admin"
	"app/handlers/adminartists"
	"app/handlers/adminreports"
	"app/handlers/adminsongs"
	"app/handlers/backlog"
	"app/handlers/chordpreviews"
	"app/handlers/chordresearch"
	"app/handlers/chordtasks"
	"app/handlers/publicationretries"
	"app/handlers/publications"
	"app/handlers/referencebatches"
	"app/handlers/sessions"
	"app/handlers/youtubesnapshots"
	"app/middleware"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	framework "go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Admin(route *routing.Router, cfg *config.Config) {
	route.Middleware(middleware.StudioGuest{}).Group(func(r *routing.Router) {
		r.Get("/admin/login", sessions.Create).Name("login")
		r.Post("/admin/login", sessions.Store).Middleware(framework.ThrottlePerMinute(10).WithBucket("admin-login"))
	})
	route.Middleware(auth.Authenticate{}).Post("/admin/logout", sessions.Destroy)
	route.Middleware(auth.Authenticate{}).Group(func(r *routing.Router) {
		r.Get("/tugas-buat-chord", chordtasks.Index)
		r.Post("/tugas-buat-chord/{song}", chordtasks.Store).Limits(web.Limits{Body: 2 << 20, Fields: 6}).Middleware(framework.ThrottlePerMinute(15).WithBucket("raw-chords"))
		r.Post("/tugas-buat-chord/{song}/dismiss", chordtasks.Dismiss).Limits(web.Limits{Body: 4096, Fields: 3}).Middleware(framework.ThrottlePerMinute(15).WithBucket("raw-chords"))
		r.Post("/tugas-buat-chord/{song}/restore", chordtasks.Restore).Limits(web.Limits{Body: 2048, Fields: 2}).Middleware(framework.ThrottlePerMinute(15).WithBucket("raw-chords"))
	})
	route.Prefix("/admin").Middleware(auth.Authenticate{}, middleware.AdminOnly{}).Group(func(r *routing.Router) {
		r.Get("/", admin.Index).Name("dashboard")
		r.Get("/publications", publications.Index)
		r.Post("/publications", publications.Update)
		r.Post("/publications/{slot}/retries", publicationretries.Store)
		r.Get("/chord-review", chordtasks.ReviewIndex)
		r.Get("/chord-research", chordresearch.Index).Middleware(framework.ThrottlePerMinute(10).WithBucket("chord-research-survey"))
		r.Get("/chord-reference-batches", referencebatches.Create)
		r.Post("/chord-reference-batches", referencebatches.Store).Limits(web.Limits{Body: 4096, Fields: 4, Uploads: (5 << 20) + 8192, Files: 1}).Middleware(framework.ThrottlePerMinute(3).WithBucket("chord-reference-batch-preview"))
		r.Post("/chord-reference-batches/apply", referencebatches.Update).Limits(web.Limits{Body: 1024, Fields: 3, Uploads: (5 << 20) + 8192, Files: 1}).Middleware(framework.ThrottlePerMinute(3).WithBucket("chord-reference-batch-apply"))
		r.Get("/chord-review/{song}", chordtasks.ReviewShow)
		r.Post("/chord-review/{song}", chordtasks.ReviewStore)
		r.Get("/backlog", backlog.Index)
		r.Post("/backlog", backlog.Store)
		r.Get("/reports", adminreports.Index)
		r.Get("/reports/{report}", adminreports.Show)
		r.Post("/reports/{report}", adminreports.Update)
		r.Get("/songs", adminsongs.Index)
		r.Get("/songs/create", adminsongs.Create)
		r.Post("/songs", adminsongs.Store)
		r.Get("/songs/{song}/edit", adminsongs.Edit)
		r.Get("/songs/{song}/youtube-snapshots", youtubesnapshots.Index)
		r.Post("/songs/{song}/youtube-snapshots", youtubesnapshots.Store)
		r.Post("/songs/{song}", adminsongs.Update)
		r.Get("/artists", adminartists.Index)
		r.Get("/artists/create", adminartists.Create)
		r.Post("/artists", adminartists.Store)
		r.Get("/artists/{artist}/edit", adminartists.Edit)
		r.Post("/artists/{artist}", adminartists.Update)
		r.Post("/chord-preview", chordpreviews.Store).Middleware(framework.ThrottlePerMinute(180).WithBucket("admin-preview"))
		r.Fallback(admin.NotFound)
	})
}
