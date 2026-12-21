package bootstrap

import (
	"app/commands"
	"app/database/migrations"
	"app/database/seeders"
	"app/middleware"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
	"context"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	framework "go.laravel.com/middleware"
	"html/template"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes:     laravel.Routes{Bare: routes.Web, Web: routes.Session, API: routes.API, APIPrefix: "/api/v1", Health: "/up"},
		Views:      resources.Views,
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
		Seeders:    seeders.All,
		Commands:   commands.All,
		Services:   laravel.BuildServices(services.New),
		ViewFuncs: func(ctx context.Context) template.FuncMap {
			return template.FuncMap{"analyticsID": func(canonical string) string { return services.AnalyticsID(ctx, canonical) }}
		},
		Schedule: commands.Schedule,
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Proxies = []string{"127.0.0.1/32", "::1/128"}
			m.Web.Append(auth.Session[models.User]{})
			m.Global.Append(middleware.CoordinatedWrites{}, middleware.AdminHeaders{}, middleware.PublicCache{})
			m.Replace(framework.HandleCORS{AllowedMethods: []string{"GET", "HEAD", "OPTIONS"}})
			m.Replace(framework.TrimStrings{Except: []string{"password", "password_confirmation", "current_password", "chordpro", "raw_chords"}})
		},
		Configure: func(cfg *config.Config, env *config.Env) {
			cfg.Database.Init = []string{"PRAGMA journal_mode=WAL", "PRAGMA busy_timeout=5000", "PRAGMA foreign_keys=ON"}
		},
	}
}
