package health

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/currency"
	"app/services"
)

type Health struct {
	Status     string     `json:"status"`
	Cache      string     `json:"cache"`
	LastUpdate *date.Date `json:"last_update"`
	Stale      bool       `json:"stale"`
}

func Show(r *web.Request) *web.Response {
	health := Health{Status: "ok", Cache: "healthy", Stale: true}

	// A health probe must answer well before the load balancer gives up, even when Redis is unreachable...
	ctx, cancel := context.WithTimeout(r, 2*time.Second)
	defer cancel()

	rates, ok, err := currency.Cached(ctx)
	if err != nil {
		r.Report(fmt.Errorf("checking the cache: %w", err))
		health.Cache = "unhealthy"
	}

	if ok {
		health.LastUpdate = &rates.Date
		health.Stale = rates.IsStale(r, services.From(r).Rates.StaleAfterDays)
	}

	return web.JSON(health)
}
