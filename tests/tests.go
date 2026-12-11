package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":           "testing",
			"APP_DEBUG":         "true",
			"CACHE_STORE":       "memory",
			"OTEL_SDK_DISABLED": "true",
			"QUEUE_CONNECTION":  "sync",
			// Pin the tunables to their defaults so a developer's shell or .env can't change test outcomes...
			"API_RATE_LIMIT":         "60",
			"TRUSTED_PROXIES":        "",
			"LARAVEL_CLOUD":          "",
			"CURRENCY_ROUNDING":      "half_up",
			"RATES_STALE_AFTER_DAYS": "3",
			"ECB_URL":                "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml",
		}),
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
