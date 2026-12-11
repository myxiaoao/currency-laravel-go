package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/ecb"
	"app/support/currency"
)

type Services struct {
	ECB   ecb.Feed
	Rates Rates
}

// Rates holds how the API rounds and ages exchange rates.
type Rates struct {
	// Rounding is how derived rates and converted amounts round halves.
	Rounding currency.Rounding
	// StaleAfterDays is how many weekdays may pass after the rates' date before /health reports them as stale.
	StaleAfterDays int
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		ECB: ecb.Feed{URL: env.String("ECB_URL", ecb.DailyURL)},
		Rates: Rates{
			Rounding:       env.Value("CURRENCY_ROUNDING", currency.HalfUp, currency.ParseRounding),
			StaleAfterDays: env.Int("RATES_STALE_AFTER_DAYS", 3),
		},
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
