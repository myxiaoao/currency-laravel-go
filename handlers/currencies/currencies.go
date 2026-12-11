package currencies

import (
	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/support/currency"
)

type Currencies struct {
	Date       date.Date `json:"date"`
	Base       string    `json:"base"`
	Currencies []string  `json:"currencies"`
}

func Index(r *web.Request) *web.Response {
	rates, err := currency.Latest(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(Currencies{
		Date:       rates.Date,
		Base:       rates.Base,
		Currencies: rates.Currencies(),
	})
}
