package services

import (
	"app/support/chordsource"
	"app/support/writers"
	"context"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"net/http"
	"time"
)

type Services struct {
	Writers                writers.Guard
	GoogleID, GoogleSecret string
	AnalyticsID            string
	GoogleLocalProxy       bool
	HTTP                   *http.Client
	ChordHTTP              *http.Client
	GitHubToken            string
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{Writers: writers.Guard{Path: env.String("GUMCHORD_WRITER_LOCK_PATH", ""), InheritedFD: env.String("GUMCHORD_WRITER_LOCK_FD", ""), Required: env.String("APP_ENV", "local") == "production"}, ChordHTTP: chordsource.NewClient(), GitHubToken: env.String("GUMCHORD_GITHUB_TOKEN", ""), AnalyticsID: env.String("GA_MEASUREMENT_ID", ""), GoogleLocalProxy: env.Bool("GOOGLE_OAUTH_LOCAL_PROXY", false), GoogleID: env.String("GOOGLE_CLIENT_ID", ""), GoogleSecret: env.String("GOOGLE_CLIENT_SECRET", ""), HTTP: &http.Client{Timeout: 20 * time.Second}}
}
func From(ctx context.Context) *Services { return laravel.ServicesOf[*Services](ctx) }
