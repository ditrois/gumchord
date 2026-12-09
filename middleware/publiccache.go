package middleware

import (
	"go.laravel.com/web"
	"net/http"
	"regexp"
)

// PublicCache only opts session-free catalogue pages into shared caching.
// Cloudflare also needs the reviewed Cache Rule in ops/cloudflare.
type PublicCache struct{}

var publicDetailPath = regexp.MustCompile(`^/(chord|artis)/[a-z0-9]+(?:-[a-z0-9]+)*$`)

func publicCachePath(path string) bool {
	switch path {
	case "/", "/chord", "/artis", "/tools/transpose", "/tools/tuner", "/tersimpan", "/tentang", "/privasi", "/sitemap.xml", "/robots.txt":
		return true
	}
	return publicDetailPath.MatchString(path)
}

func (PublicCache) Handle(r *web.Request, next web.Next) *web.Response {
	response := next(r)
	if !publicCachePath(r.URL.Path) {
		return response
	}
	// Never share error/redirect responses, query variants, authenticated requests,
	// or responses that another handler has already marked private.
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) ||
		r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" ||
		response.Status != http.StatusOK || response.Header.Get("Set-Cookie") != "" ||
		response.Header.Get("Cache-Control") != "" || response.Header.Get("Vary") != "" {
		return response.WithHeader("Cache-Control", "no-store, private")
	}
	return response.WithHeader("Cache-Control", "public, max-age=0, s-maxage=300, must-revalidate")
}
