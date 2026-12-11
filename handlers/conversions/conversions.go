package conversions

import (
	"strings"

	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/services"
	"app/support/currency"
)

type ConversionQuery struct {
	From   string          `json:"from"`
	To     string          `json:"to"`
	Amount numeric.Decimal `json:"amount"`
}

func (q *ConversionQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.From, rule.Required, rule.Regex(`^[A-Za-z]{3}$`)),
		rule.Field(&q.To, rule.Required, rule.Regex(`^[A-Za-z]{3}$`)),
		rule.Field(&q.Amount, rule.Required, rule.Min(0)),
	)
}

func Show(r *web.Request) *web.Response {
	query, err := r.Query[ConversionQuery]()
	if err != nil {
		return web.Fail(err)
	}

	rates, err := currency.Latest(r)
	if err != nil {
		return web.Fail(err)
	}

	conversion, err := rates.Convert(
		strings.ToUpper(query.From),
		strings.ToUpper(query.To),
		query.Amount,
		services.From(r).Rates.Rounding,
	)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(conversion)
}
