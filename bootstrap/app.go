package bootstrap

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/commands"
	"app/currency"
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

		m.API.Append(throttle(limit))
	})

	return nil
}

// throttle counts attempts in the cache, so a cache outage answers 503 here just as it does in the handlers...
func throttle(limit int) web.MiddlewareFunc {
	limiter := middleware.ThrottlePerMinute(limit)

	return func(r *web.Request, next web.Next) *web.Response {
		reached := false
		res := limiter.Handle(r, func(r *web.Request) *web.Response {
			reached = true

			return next(r)
		})

		if err := res.Cause(); !reached && web.StatusOf(err) >= http.StatusInternalServerError {
			return web.Fail(currency.CacheUnavailable(fmt.Errorf("counting the rate limit attempt: %w", err)))
		}

		return res
	}
}

func atLeastOne(value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return 0, errors.New("isn't a whole number of at least 1")
	}

	return n, nil
}
