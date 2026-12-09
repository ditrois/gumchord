package tests

import (
	"app/bootstrap"
	"go.laravel.com/laraveltest"
	"testing"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	defaults := []laraveltest.Option{laraveltest.Env(map[string]string{
		"GA_MEASUREMENT_ID": "", "APP_ENV": "testing", "APP_DEBUG": "true", "APP_URL": "http://localhost:8510", "DATABASE_URL": "sqlite:storage/testing.sqlite", "CACHE_STORE": "memory", "SESSION_DRIVER": "memory", "QUEUE_CONNECTION": "sync", "OTEL_SDK_DISABLED": "true",
	}), laraveltest.RefreshDatabase}
	return laraveltest.New(t, bootstrap.Options(), append(defaults, with...)...)
}
