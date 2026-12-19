package middleware

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"
	framework "go.laravel.com/middleware"
	"go.laravel.com/web"
)

const (
	catalogueBrowse = iota
	catalogueSearch
	catalogueSheet
)

var catalogueLimits = [...]struct {
	name  string
	limit framework.Throttle
}{
	catalogueBrowse: {"browse", framework.ThrottlePerMinute(24).WithBucket("public-catalogue-browse")},
	catalogueSearch: {"search", framework.ThrottlePerMinute(36).WithBucket("public-catalogue-search")},
	catalogueSheet:  {"song_detail", framework.ThrottlePerMinute(60).WithBucket("public-catalogue-song-detail")},
}

type CatalogueAPI struct {
	mu     sync.Mutex
	window time.Time
	counts [len(catalogueLimits)]catalogueCounts
}

type catalogueCounts struct {
	requests, limited, nearLimit, clientErrors, serverErrors int
}

func (m *CatalogueAPI) Handle(r *web.Request, next web.Next) *web.Response {
	category := catalogueBrowse
	switch {
	case r.PathValue("song") != "":
		category = catalogueSheet
	case r.PathValue("artist") == "" && strings.TrimSpace(r.URL.Query().Get("q")) != "":
		category = catalogueSearch
	}
	response := catalogueLimits[category].limit.Handle(r, next)
	remaining, err := strconv.Atoi(response.Header.Get("X-RateLimit-Remaining"))
	m.record(date.Now(r).UTC().Truncate(time.Minute), category, response.Status, err == nil && remaining <= 3)
	return response
}

func (m *CatalogueAPI) record(minute time.Time, category, status int, nearLimit bool) {
	m.mu.Lock()
	var completed [len(catalogueLimits)]catalogueCounts
	completedAt := m.window
	if m.window.Before(minute) {
		completed = m.counts
		m.window, m.counts = minute, [len(catalogueLimits)]catalogueCounts{}
	}
	count := &m.counts[category]
	count.requests++
	if nearLimit {
		count.nearLimit++
	}
	switch {
	case status == http.StatusTooManyRequests:
		count.limited++
	case status >= http.StatusInternalServerError:
		count.serverErrors++
	case status >= http.StatusBadRequest:
		count.clientErrors++
	}
	m.mu.Unlock()
	for i, count := range completed {
		if count.requests == 0 {
			continue
		}
		// Keep this aggregate independent of request-scoped logging fields.
		slog.Info("catalogue API traffic", "minute_utc", completedAt.Format(time.RFC3339),
			"category", catalogueLimits[i].name, "requests", count.requests, "limited", count.limited,
			"near_limit", count.nearLimit, "client_errors", count.clientErrors, "server_errors", count.serverErrors)
	}
}
