package feature_test

import (
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/numeric"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/currency"
	"app/tests"
)

func storeRates(t *testing.T, client *laraveltest.Client) {
	t.Helper()

	day, err := date.Parse("2024-12-04")
	if err != nil {
		t.Fatal(err)
	}

	rates := currency.Rates{
		Date: day,
		Base: "EUR",
		Rates: currency.Quotes{
			"USD": numeric.MustParse("1.05"),
			"GBP": numeric.MustParse("0.85"),
			"JPY": numeric.MustParse("158.2"),
		},
	}
	if err := rates.Remember(client.Context()); err != nil {
		t.Fatal(err)
	}
}

func at(t *testing.T, timestamp string) time.Time {
	t.Helper()

	moment, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		t.Fatal(err)
	}

	return moment
}

func TestTheRootListsTheEndpoints(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Get("/").AssertOK().AssertJSON(map[string]any{
		"status": "ok",
		"endpoints": map[string]any{
			"convert":    "GET /api/convert?from=<FROM>&to=<TO>&amount=<AMOUNT>",
			"currencies": "GET /api/currencies",
		},
	})
}

func TestTheHealthCheckReportsTheLastUpdate(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Get("/health").AssertOK().AssertExactJSON(map[string]any{
		"status":      "ok",
		"cache":       "healthy",
		"last_update": nil,
		"stale":       true,
	})

	storeRates(t, client)

	client.Get("/health").AssertJSONPath("last_update", "2024-12-04")
}

func TestRatesGoStaleAfterThreeWeekdaysWithoutAnUpdate(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	// Thursday, Friday, and Monday have passed since Wednesday's rates...
	client.TravelTo(at(t, "2024-12-09T12:00:00Z"))

	client.Get("/health").
		AssertJSONPath("cache", "healthy").
		AssertJSONPath("stale", false)

	client.Travel(24 * time.Hour)

	client.Get("/health").
		AssertJSONPath("status", "ok").
		AssertJSONPath("last_update", "2024-12-04").
		AssertJSONPath("stale", true)
}

func TestTheStalenessThresholdMayBeConfigured(t *testing.T) {
	t.Parallel()

	client := tests.New(t, laraveltest.Env(map[string]string{"RATES_STALE_AFTER_DAYS": "5"}))
	storeRates(t, client)

	client.TravelTo(at(t, "2024-12-10T12:00:00Z"))

	client.Get("/health").AssertJSONPath("stale", false)

	client.Travel(48 * time.Hour)

	client.Get("/health").AssertJSONPath("stale", true)
}

func unreachableCache() laraveltest.Option {
	return laraveltest.Env(map[string]string{
		"CACHE_STORE": "redis",
		"REDIS_URL":   "redis://127.0.0.1:1",
	})
}

func TestTheHealthCheckReportsAnUnreachableCache(t *testing.T) {
	t.Parallel()

	client := tests.New(t, unreachableCache())

	client.Get("/health").AssertOK().AssertExactJSON(map[string]any{
		"status":      "ok",
		"cache":       "unhealthy",
		"last_update": nil,
		"stale":       true,
	})
}

func TestSupportedCurrenciesIncludeTheBase(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	client.Get("/api/currencies").AssertOK().AssertExactJSON(map[string]any{
		"date":       "2024-12-04",
		"base":       "EUR",
		"currencies": []any{"EUR", "GBP", "JPY", "USD"},
	})
}

func TestLatestRatesAreQuotedAgainstTheEuro(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	client.Get("/api/latest").AssertOK().AssertExactJSON(map[string]any{
		"date":  "2024-12-04",
		"base":  "EUR",
		"rates": map[string]any{"GBP": "0.85", "JPY": "158.2", "USD": "1.05"},
	})
}

func TestLatestRatesMayUseAnotherBase(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	client.Get("/api/latest?base=usd").
		AssertOK().
		AssertJSONPath("base", "USD").
		AssertJSONPath("rates.EUR", "0.952381").
		AssertJSONPath("rates.JPY", "150.667").
		AssertJSONMissingPath("rates.USD")
}

func TestLatestRatesRejectAnUnknownBase(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	client.Get("/api/latest?base=XXX").
		AssertNotFound().
		AssertJSON(map[string]any{"message": "Currency code 'XXX' not found in exchange rates"})
}

func TestAmountsAreConvertedWithTheCrossRate(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	client.Get("/api/convert?from=usd&to=EUR&amount=100.50").
		AssertOK().
		AssertExactJSON(map[string]any{
			"from":   "USD",
			"to":     "EUR",
			"amount": "100.50",
			"result": "95.71",
			"rate":   "0.952381",
			"date":   "2024-12-04",
		})
}

func TestAZeroAmountConvertsToZero(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	client.Get("/api/convert?from=USD&to=JPY&amount=0").
		AssertOK().
		AssertJSONPath("result", "0")
}

func TestHalvesRoundUpUnlessConfiguredOtherwise(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	client.Get("/api/convert?from=EUR&to=USD&amount=0.10").AssertJSONPath("result", "0.11")
}

func TestHalvesMayBeConfiguredToRoundToEven(t *testing.T) {
	t.Parallel()

	client := tests.New(t, laraveltest.Env(map[string]string{"CURRENCY_ROUNDING": "half_even"}))
	storeRates(t, client)

	client.Get("/api/convert?from=EUR&to=USD&amount=0.10").AssertJSONPath("result", "0.10")
}

func TestConversionsValidateTheirQuery(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	client.Get("/api/convert?from=US&to=EUR&amount=-1").
		AssertBadRequest().
		AssertJSONStructure(map[string]any{"errors": []any{"from", "amount"}}).
		AssertJSONMissingPath("errors.to")

	client.Get("/api/convert?from=USD&to=EUR").
		AssertBadRequest().
		AssertJSONPath("errors.amount.0", "The amount field is required.")
}

func TestConversionsRejectAnUnknownCurrency(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	client.Get("/api/convert?from=USD&to=XXX&amount=1").AssertNotFound()
}

func TestNothingIsServedBeforeTheFirstUpdate(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	unavailable := map[string]any{"message": "No exchange rates available. Please try again later."}

	client.Get("/api/latest").AssertServiceUnavailable().AssertJSON(unavailable)
	client.Get("/api/convert?from=USD&to=EUR&amount=1").AssertServiceUnavailable()
	client.Get("/api/currencies").AssertServiceUnavailable().AssertJSON(unavailable)
}

func TestAnUnreachableCacheMakesTheAPIUnavailable(t *testing.T) {
	t.Parallel()

	client := tests.New(t, unreachableCache())

	client.Get("/api/latest").
		AssertServiceUnavailable().
		AssertHeader("Retry-After", "60").
		AssertHeaderMissing("Cache-Control").
		AssertErrorWhere(func(*net.OpError) bool { return true })
}

func TestAFailedRatesReadIsUnavailable(t *testing.T) {
	t.Parallel()

	client := tests.New(t, unreachableCache())

	_, err := currency.Latest(client.Context())

	if web.StatusOf(err) != http.StatusServiceUnavailable {
		t.Errorf("got status %d for %v, want 503", web.StatusOf(err), err)
	}
	if _, ok := errors.AsType[*net.OpError](err); !ok {
		t.Errorf("got %v, want the cache's network error as the cause", err)
	}
}

func TestRateResponsesMayBeCachedPublicly(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	for _, uri := range []string{"/api/latest", "/api/convert?from=USD&to=EUR&amount=1", "/api/currencies"} {
		client.Get(uri).
			AssertOK().
			AssertHeader("Cache-Control", "public, max-age=600").
			AssertHeaderPresent("ETag")
	}
}

func TestUnchangedRatesAreNotSentAgain(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	storeRates(t, client)

	etag := client.Get("/api/latest").Header.Get("ETag")

	client.WithHeader("If-None-Match", etag).Get("/api/latest").
		AssertNotModified().
		AssertHeader("ETag", etag).
		AssertHeaderMissing("Content-Type")

	client.WithHeader("If-None-Match", etag).Get("/api/latest?base=USD").AssertOK()
}

func TestErrorsAreNotCached(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Get("/api/latest").
		AssertServiceUnavailable().
		AssertHeaderMissing("Cache-Control").
		AssertHeaderMissing("ETag")

	storeRates(t, client)

	client.Get("/api/convert?from=USD&to=EUR").
		AssertBadRequest().
		AssertHeaderMissing("Cache-Control").
		AssertHeaderMissing("ETag")

	client.Get("/api/latest?base=XXX").
		AssertNotFound().
		AssertHeaderMissing("Cache-Control")
}

func TestAPIRequestsAreRateLimitedPerClient(t *testing.T) {
	t.Parallel()

	client := tests.New(t, laraveltest.Env(map[string]string{"API_RATE_LIMIT": "2"}))
	storeRates(t, client)

	client.Get("/api/latest").
		AssertOK().
		AssertHeader("X-RateLimit-Limit", "2").
		AssertHeader("X-RateLimit-Remaining", "1")
	client.Get("/api/currencies").AssertOK()

	client.Get("/api/latest").
		AssertTooManyRequests().
		AssertHeaderPresent("Retry-After").
		AssertHeaderMissing("Cache-Control").
		AssertErrorWhere(func(*rate.TooManyAttemptsError) bool { return true })

	client.WithIP("203.0.113.7").Get("/api/latest").AssertOK()

	client.Travel(time.Minute)

	client.Get("/api/latest").AssertOK()
}

func TestStatusRoutesAreNotRateLimited(t *testing.T) {
	t.Parallel()

	client := tests.New(t, laraveltest.Env(map[string]string{"API_RATE_LIMIT": "2"}))

	for range 5 {
		client.Get("/").AssertOK().AssertHeaderMissing("X-RateLimit-Limit")
		client.Get("/health").AssertOK().AssertHeaderMissing("X-RateLimit-Limit")
		client.Get("/up").AssertOK()
	}
}

func TestForwardedAddressesAreIgnoredByDefault(t *testing.T) {
	t.Parallel()

	client := tests.New(t, laraveltest.Env(map[string]string{"API_RATE_LIMIT": "2"}))
	storeRates(t, client)

	for _, address := range []string{"203.0.113.1", "203.0.113.2"} {
		client.WithHeader("X-Forwarded-For", address).Get("/api/latest").AssertOK()
	}

	client.WithHeader("X-Forwarded-For", "203.0.113.3").Get("/api/latest").AssertTooManyRequests()
}

func TestTrustedProxiesIdentifyClientsByTheirForwardedAddress(t *testing.T) {
	t.Parallel()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"API_RATE_LIMIT":  "1",
		"TRUSTED_PROXIES": "10.0.0.0/8",
	}))
	storeRates(t, client)

	for _, address := range []string{"203.0.113.1", "203.0.113.2"} {
		client.WithIP("10.0.0.2").WithHeader("X-Forwarded-For", address).Get("/api/latest").AssertOK()
	}

	client.WithIP("10.0.0.3").WithHeader("X-Forwarded-For", "203.0.113.1").Get("/api/latest").AssertTooManyRequests()
}

func TestForwardedAddressesAreIgnoredOnLaravelCloudUnlessProxiesAreTrusted(t *testing.T) {
	t.Parallel()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"API_RATE_LIMIT": "1",
		"LARAVEL_CLOUD":  "true",
	}))
	storeRates(t, client)

	client.WithHeader("X-Forwarded-For", "203.0.113.1").Get("/api/latest").AssertOK()
	client.WithHeader("X-Forwarded-For", "203.0.113.2").Get("/api/latest").AssertTooManyRequests()
}
