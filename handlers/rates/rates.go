package rates

import (
	"strings"

	"go.laravel.com/web"

	"app/services"
	"app/support/currency"
)

type RateFilters struct {
	Base string `json:"base"`
}

func Index(r *web.Request) *web.Response {
	filters, err := r.Query[RateFilters]()
	if err != nil {
		return web.Fail(err)
	}

	rates, err := currency.Latest(r)
	if err != nil {
		return web.Fail(err)
	}

	if filters.Base != "" {
		rates, err = rates.Rebase(strings.ToUpper(filters.Base), services.From(r).Rates.Rounding)
		if err != nil {
			return web.Fail(err)
		}
	}

	return web.JSON(rates)
}
