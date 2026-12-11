package bootstrap

import (
	"errors"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/middleware"

	"app/commands"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			API:    routes.API,
			Bare:   routes.Status,
			Health: "/up",
		},
		Register: register,

		Commands: commands.All,
		Schedule: commands.Schedule,

		Services: laravel.BuildServices(services.New),
	}
}

// register reads the proxy and rate limit settings, which the middleware needs before any request arrives...
func register(app *laravel.Registrar) error {
	proxies := app.Env().List("TRUSTED_PROXIES")
	limit := app.Env().Value("API_RATE_LIMIT", 60, atLeastOne)

	app.Middleware(func(m *laravel.Middleware) {
		// Any client can forge X-Forwarded-*, so trust only the listed proxies, even on Laravel Cloud...
		m.Proxies = proxies

		m.API.Append(middleware.ThrottlePerMinute(limit))
	})

	return nil
}

func atLeastOne(value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return 0, errors.New("isn't a whole number of at least 1")
	}

	return n, nil
}
