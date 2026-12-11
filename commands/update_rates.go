package commands

import (
	"context"
	"fmt"

	"go.laravel.com/console"

	"app/services"
)

// UpdateRates fetches the latest exchange rates from the European Central Bank and stores them.
type UpdateRates struct{}

func (*UpdateRates) Name() string { return "rates:update" }
func (*UpdateRates) Description() string {
	return "Fetch the latest exchange rates from the European Central Bank and store them"
}

func (*UpdateRates) Run(ctx context.Context, c *console.Console) error {
	rates, err := services.From(ctx).ECB.Latest(ctx)
	if err != nil {
		return err
	}

	if err := rates.Remember(ctx); err != nil {
		return fmt.Errorf("storing the exchange rates: %w", err)
	}

	c.Successf("Stored %d exchange rates for %s.", len(rates.Rates), rates.Date)

	return nil
}
