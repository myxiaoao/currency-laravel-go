package home

import (
	"go.laravel.com/config"
	"go.laravel.com/web"
)

const version = "0.1.0"

type Home struct {
	Status    string    `json:"status"`
	Service   string    `json:"service"`
	Version   string    `json:"version"`
	Endpoints Endpoints `json:"endpoints"`
}

type Endpoints struct {
	Health      string `json:"health"`
	LatestRates string `json:"latest_rates"`
	Convert     string `json:"convert"`
	Currencies  string `json:"currencies"`
}

func Show(r *web.Request) *web.Response {
	return web.JSON(Home{
		Status:  "ok",
		Service: config.From(r).App.Name,
		Version: version,
		Endpoints: Endpoints{
			Health:      "GET /health",
			LatestRates: "GET /api/latest?base=<CURRENCY>",
			Convert:     "GET /api/convert?from=<FROM>&to=<TO>&amount=<AMOUNT>",
			Currencies:  "GET /api/currencies",
		},
	})
}
