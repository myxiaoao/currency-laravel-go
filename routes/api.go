package routes

import (
	"time"

	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/handlers/conversions"
	"app/handlers/currencies"
	"app/handlers/rates"
)

func API(route *routing.Router, cfg *config.Config) {
	// The rates are polled hourly, so caching for a fraction of that adds little delay...
	cached := route.Middleware(middleware.CacheHeaders{Public: true, MaxAge: 10 * time.Minute, ETag: true})

	cached.Get("/latest", rates.Index)
	cached.Get("/convert", conversions.Show)
	cached.Get("/currencies", currencies.Index)
}
