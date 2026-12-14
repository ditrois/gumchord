package middleware

import (
	"app/models"
	"go.laravel.com/auth"
	"go.laravel.com/web"
	"strings"
)

type StudioGuest struct{}

func (StudioGuest) Handle(r *web.Request, next web.Next) *web.Response {
	if user := models.CurrentUser(r); user != nil {
		if user.IsAdmin {
			return web.Redirect("/admin")
		}
		if user.CanSubmitChords {
			return web.Redirect("/tugas-buat-chord")
		}
	}
	return next(r)
}

type AdminOnly struct{}

func (AdminOnly) Handle(r *web.Request, next web.Next) *web.Response {
	if err := auth.Authorize(r, models.ManageCatalogue()); err != nil {
		if r.Method == "GET" && !r.ExpectsJSON() {
			return web.View("admin.denied", struct{ Title, Active string }{"Akses Studio — GumChord", ""}).WithStatus(403)
		}
		return web.Fail(err)
	}
	return next(r)
}

type AdminHeaders struct{}

func (AdminHeaders) Handle(r *web.Request, next web.Next) *web.Response {
	response := next(r)
	if strings.HasPrefix(r.URL.Path, "/api/") {
		response.WithHeader("Cache-Control", "no-store").WithHeader("X-Robots-Tag", "noindex, nofollow").WithHeader("X-Content-Type-Options", "nosniff")
	}
	if r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/") || r.URL.Path == "/tugas-buat-chord" || strings.HasPrefix(r.URL.Path, "/tugas-buat-chord/") {
		response.WithHeader("Cache-Control", "no-store, private").WithHeader("X-Robots-Tag", "noindex, nofollow").WithHeader("X-Frame-Options", "DENY").WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Referrer-Policy", "same-origin")
	}
	if strings.HasPrefix(r.URL.Path, "/auth/") || strings.HasSuffix(r.URL.Path, "/komentar") {
		response.WithHeader("Cache-Control", "no-store, private").WithHeader("X-Robots-Tag", "noindex, nofollow").WithHeader("Referrer-Policy", "no-referrer").WithHeader("X-Content-Type-Options", "nosniff").WithHeader("X-Frame-Options", "SAMEORIGIN")
	}
	if r.URL.Path == "/kontak" || r.URL.Path == "/request-chord" {
		response.WithHeader("Cache-Control", "no-store, private").WithHeader("X-Frame-Options", "DENY").WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Referrer-Policy", "same-origin")
		if r.URL.RawQuery != "" {
			response.WithHeader("X-Robots-Tag", "noindex, follow")
		}
	}
	return response
}
