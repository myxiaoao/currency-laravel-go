package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/health"
	"app/handlers/home"
)

// Status registers the service's own routes outside /api, so they're never rate limited or cached...
func Status(route *routing.Router, cfg *config.Config) {
	route.Get("/", home.Show)
	route.Get("/health", health.Show)
}
