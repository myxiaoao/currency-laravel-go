package health

import (
	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/services"
	"app/support/currency"
)

type Health struct {
	Status     string     `json:"status"`
	Cache      string     `json:"cache"`
	LastUpdate *date.Date `json:"last_update"`
	Stale      bool       `json:"stale"`
}

func Show(r *web.Request) *web.Response {
	health := Health{Status: "ok", Cache: "healthy", Stale: true}

	rates, ok, err := currency.Cached(r)
	if err != nil {
		r.Report(err)
		health.Cache = "unhealthy"
	}

	if ok {
		health.LastUpdate = &rates.Date
		health.Stale = rates.IsStale(r, services.From(r).Rates.StaleAfterDays)
	}

	return web.JSON(health)
}
