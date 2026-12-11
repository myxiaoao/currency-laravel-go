package commands

import (
	"context"

	"go.laravel.com/schedule"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	// The ECB publishes around 16:00 CET, which moves in UTC with daylight saving, so poll hourly instead of guessing...
	s.Command("rates:update").Hourly().OnOneRunner()
}
