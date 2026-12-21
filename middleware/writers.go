package middleware

import (
	"app/services"
	"go.laravel.com/web"
	"net/http"
)

type CoordinatedWrites struct{}

func (CoordinatedWrites) Handle(r *web.Request, next web.Next) *web.Response {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return next(r)
	}
	ctx, release, err := services.From(r).Writers.Acquire(r)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable).WithHeader("Retry-After", "5").WithHeader("Cache-Control", "no-store, private")
	}
	defer release()
	return next(r.WithContext(ctx))
}
