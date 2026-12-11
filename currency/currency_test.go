package currency

import (
	"errors"
	"reflect"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
)

func rates() Rates {
	day, _ := date.Parse("2024-12-04")

	return Rates{
		Date: day,
		Base: "EUR",
		Rates: Quotes{
			"USD": numeric.MustParse("1.05"),
			"GBP": numeric.MustParse("0.85"),
			"JPY": numeric.MustParse("158.2"),
		},
	}
}

func convert(t *testing.T, from, to, amount string, rounding Rounding) Conversion {
	t.Helper()

	conversion, err := rates().Convert(from, to, numeric.MustParse(amount), rounding)
	if err != nil {
		t.Fatal(err)
	}

	return conversion
}

func assertConversion(t *testing.T, from, to, amount, rate, result string) {
	t.Helper()

	conversion := convert(t, from, to, amount, HalfUp)
	if conversion.Rate.String() != rate || conversion.Result.String() != result {
		t.Errorf("%s %s to %s gave rate %s and result %s, want %s and %s",
			amount, from, to, conversion.Rate, conversion.Result, rate, result)
	}
}

func TestConvertingToTheSameCurrencyKeepsTheAmount(t *testing.T) {
	t.Parallel()

	assertConversion(t, "USD", "USD", "100", "1", "100.00")
}

func TestConvertingFromTheBaseUsesThePublishedRate(t *testing.T) {
	t.Parallel()

	assertConversion(t, "EUR", "USD", "100", "1.05", "105.00")
}

func TestRatesKeepSixSignificantFigures(t *testing.T) {
	t.Parallel()

	assertConversion(t, "USD", "EUR", "100", "0.952381", "95.24")
	assertConversion(t, "USD", "GBP", "1", "0.809524", "0.81")
}

func TestTinyRatesKeepTheirSignificantFigures(t *testing.T) {
	t.Parallel()

	tiny := rates()
	tiny.Rates["IDR"] = numeric.MustParse("16716.54")

	conversion, err := tiny.Convert("IDR", "EUR", numeric.MustParse("1"), HalfUp)
	if err != nil {
		t.Fatal(err)
	}

	if conversion.Rate.String() != "0.000059821" {
		t.Errorf("the rate is %s", conversion.Rate)
	}
}

func TestAmountsRoundToTheTargetCurrencysMinorUnit(t *testing.T) {
	t.Parallel()

	assertConversion(t, "USD", "JPY", "100", "150.667", "15067")
}

func TestAmountsAreComputedFromTheUnroundedRate(t *testing.T) {
	t.Parallel()

	// 1,000,000 × 0.952381 would give 952381.00...
	if result := convert(t, "USD", "EUR", "1000000", HalfUp).Result.String(); result != "952380.95" {
		t.Errorf("the result is %s", result)
	}
}

func TestHalvesRoundUpByDefault(t *testing.T) {
	t.Parallel()

	if result := convert(t, "EUR", "USD", "0.10", HalfUp).Result.String(); result != "0.11" {
		t.Errorf("the result is %s", result)
	}
}

func TestHalvesMayRoundToEven(t *testing.T) {
	t.Parallel()

	if result := convert(t, "EUR", "USD", "0.10", HalfEven).Result.String(); result != "0.10" {
		t.Errorf("the result is %s", result)
	}
	if result := convert(t, "EUR", "USD", "0.30", HalfEven).Result.String(); result != "0.32" {
		t.Errorf("the result is %s", result)
	}
}

func TestRoundingModesParseFromTheirNames(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]Rounding{"half_up": HalfUp, "half_even": HalfEven} {
		if got, err := ParseRounding(name); err != nil || got != want {
			t.Errorf("%s parsed as %v (%v)", name, got, err)
		}
	}

	if _, err := ParseRounding("bankers"); err == nil {
		t.Error("bankers parsed")
	}
}

func TestConvertingAnUnknownCurrencyFails(t *testing.T) {
	t.Parallel()

	_, err := rates().Convert("USD", "XXX", numeric.MustParse("100"), HalfUp)

	if missing, ok := errors.AsType[*NotFoundError](err); !ok || missing.Currency != "XXX" {
		t.Errorf("got %v, want a NotFoundError for XXX", err)
	}
}

func TestARoundTripLandsOnTheSameAmount(t *testing.T) {
	t.Parallel()

	there := convert(t, "USD", "JPY", "1000", HalfUp)

	back, err := rates().Convert("JPY", "USD", there.Result, HalfUp)
	if err != nil {
		t.Fatal(err)
	}

	if back.Result.String() != "1000.00" {
		t.Errorf("the round trip gave %s", back.Result)
	}
}

func TestRebasingOnTheCurrentBaseChangesNothing(t *testing.T) {
	t.Parallel()

	rebased, err := rates().Rebase("EUR", HalfUp)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(rebased, rates()) {
		t.Errorf("rebased to %+v", rebased)
	}
}

func TestRebasingQuotesEveryRateAgainstTheNewBase(t *testing.T) {
	t.Parallel()

	rebased, err := rates().Rebase("USD", HalfUp)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{"EUR": "0.952381", "GBP": "0.809524", "JPY": "150.667"}
	if rebased.Base != "USD" || len(rebased.Rates) != len(want) {
		t.Fatalf("rebased to %+v", rebased)
	}
	for currency, rate := range want {
		if got := rebased.Rates[currency].String(); got != rate {
			t.Errorf("%s is %s, want %s", currency, got, rate)
		}
	}
}

func TestRebasingOnAnUnknownCurrencyFails(t *testing.T) {
	t.Parallel()

	if _, err := rates().Rebase("XXX", HalfUp); err == nil {
		t.Error("rebased on XXX")
	}
}

func TestQuotesEncodeInCurrencyOrder(t *testing.T) {
	t.Parallel()

	for range 20 {
		body, err := rates().Rates.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}

		if string(body) != `{"GBP":"0.85","JPY":"158.2","USD":"1.05"}` {
			t.Fatalf("encoded %s", body)
		}
	}
}
