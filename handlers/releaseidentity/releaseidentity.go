package releaseidentity

import (
	"app/support/releaseinfo"
	"go.laravel.com/web"
	"net/http"
)

func Show(*web.Request) *web.Response {
	headers := func(response *web.Response) *web.Response {
		return response.WithHeader("Cache-Control", "no-store, private").WithHeader("X-Robots-Tag", "noindex, nofollow")
	}

	if !releaseinfo.Known() {
		return headers(web.Text("Release identity unavailable").WithStatus(http.StatusServiceUnavailable))
	}

	return headers(web.JSON(map[string]string{"commit": releaseinfo.Commit}))
}
