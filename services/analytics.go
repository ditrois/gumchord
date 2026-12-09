package services

import (
	"context"
	"go.laravel.com/config"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var analyticsMeasurementID = regexp.MustCompile(`^G-[A-Z0-9]{6,20}$`)
var analyticsPublicPath = regexp.MustCompile(`^/(?:chord(?:/[a-z0-9]+(?:-[a-z0-9]+)*)?|artis(?:/[a-z0-9]+(?:-[a-z0-9]+)*)?|lagu/[a-z0-9]+(?:-[a-z0-9]+)*|tools/(?:transpose|tuner)|tersimpan|tentang|privasi)?$`)

func AnalyticsID(ctx context.Context, canonical string) string {
	id := strings.TrimSpace(From(ctx).AnalyticsID)
	page, err := url.Parse(canonical)
	root, rootErr := url.Parse(config.From(ctx).App.URL)
	if !analyticsMeasurementID.MatchString(id) || err != nil || rootErr != nil || page.Scheme != root.Scheme || page.Host != root.Host || page.User != nil || page.Fragment != "" || !analyticsPublicPath.MatchString(page.Path) {
		return ""
	}
	if page.RawQuery != "" {
		n, err := strconv.Atoi(page.Query().Get("page"))
		if err != nil || n < 2 || n > 10000 || page.RawQuery != "page="+strconv.Itoa(n) || (page.Path != "/chord" && !strings.HasPrefix(page.Path, "/artis/")) {
			return ""
		}
	}
	return id
}
