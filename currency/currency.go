package currency

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/numeric"
	"go.laravel.com/web"
)

const cacheKey = "exchange_rates:latest"

// Quote derived rates to six significant figures, as EC 1103/97 does for euro conversion rates...
const ratePrecision = 6

// Rates are one day's exchange rates, each quoting how much of a currency one unit of Base buys.
type Rates struct {
	Date  date.Date `json:"date"`
	Base  string    `json:"base"`
	Rates Quotes    `json:"rates"`
}

// Quotes maps currency codes to their rates against the base.
type Quotes map[string]numeric.Decimal

// Conversion is an amount converted from one currency to another.
type Conversion struct {
	From   string          `json:"from"`
	To     string          `json:"to"`
	Amount numeric.Decimal `json:"amount"`
	Result numeric.Decimal `json:"result"`
	Rate   numeric.Decimal `json:"rate"`
	Date   date.Date       `json:"date"`
}

// Rounding is how derived rates and converted amounts round halves.
type Rounding int

const (
	// HalfUp rounds halves away from zero, the commercial convention EC 1103/97 prescribes.
	HalfUp Rounding = iota
	// HalfEven rounds halves to the nearest even digit, also known as banker's rounding.
	HalfEven
)

// A NotFoundError means the rates don't quote a currency.
type NotFoundError struct {
	Currency string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("Currency code '%s' not found in exchange rates", e.Currency)
}

func (e *NotFoundError) StatusCode() int {
	return http.StatusNotFound
}

func ParseRounding(name string) (Rounding, error) {
	switch name {
	case "half_up":
		return HalfUp, nil
	case "half_even":
		return HalfEven, nil
	}

	return HalfUp, errors.New("isn't half_up or half_even")
}

func Latest(ctx context.Context) (Rates, error) {
	rates, ok, err := Cached(ctx)
	if err != nil {
		return Rates{}, CacheUnavailable(fmt.Errorf("reading the cached exchange rates: %w", err))
	}
	if !ok {
		return Rates{}, web.Errorf(http.StatusServiceUnavailable, "No exchange rates available. Please try again later.")
	}

	return rates, nil
}

// CacheUnavailable answers a failed cache read with a 503, since the client may retry once the cache is back...
func CacheUnavailable(err error) error {
	return &web.Error{
		Status: http.StatusServiceUnavailable,
		Header: http.Header{"Retry-After": {"60"}},
		Err:    err,
	}
}

func Cached(ctx context.Context) (Rates, bool, error) {
	return cache.Get[Rates](ctx, cacheKey)
}

func (r Rates) Remember(ctx context.Context) error {
	// Outlive weekends and holidays when the ECB publishes nothing...
	return cache.Put(ctx, cacheKey, r, 30*24*time.Hour)
}

func (r Rates) Currencies() []string {
	currencies := append(slices.Collect(maps.Keys(r.Rates)), r.Base)
	slices.Sort(currencies)

	return currencies
}

func (r Rates) IsStale(ctx context.Context, afterDays int) bool {
	today := date.TodayIn(ctx, time.UTC)

	// The ECB publishes only on weekdays, so weekends never count against the rates...
	weekdays := 0
	for day := r.Date.AddDays(1); !day.After(today); day = day.AddDays(1) {
		if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			weekdays++
		}
	}

	return weekdays > afterDays
}

func (r Rates) Convert(from, to string, amount numeric.Decimal, rounding Rounding) (Conversion, error) {
	fromRate, err := r.rate(from)
	if err != nil {
		return Conversion{}, err
	}
	toRate, err := r.rate(to)
	if err != nil {
		return Conversion{}, err
	}

	cross := new(big.Rat).Quo(toRate, fromRate)
	result := new(big.Rat).Mul(exact(amount), cross)

	return Conversion{
		From:   from,
		To:     to,
		Amount: amount,
		Result: rounding.places(result, minorUnits(to)),
		Rate:   rounding.figures(cross, ratePrecision),
		Date:   r.Date,
	}, nil
}

func (r Rates) Rebase(base string, rounding Rounding) (Rates, error) {
	if base == r.Base {
		return r, nil
	}

	baseRate, err := r.rate(base)
	if err != nil {
		return Rates{}, err
	}

	quotes := Quotes{r.Base: rounding.figures(new(big.Rat).Inv(baseRate), ratePrecision)}
	for currency, rate := range r.Rates {
		if currency != base {
			quotes[currency] = rounding.figures(new(big.Rat).Quo(exact(rate), baseRate), ratePrecision)
		}
	}

	return Rates{Date: r.Date, Base: base, Rates: quotes}, nil
}

func (r Rates) rate(currency string) (*big.Rat, error) {
	if currency == r.Base {
		return big.NewRat(1, 1), nil
	}

	rate, ok := r.Rates[currency]
	if !ok {
		return nil, &NotFoundError{Currency: currency}
	}

	return exact(rate), nil
}

// encoding/json/v2 leaves map order unspecified, and an unstable body would change the ETag...
func (q Quotes) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]numeric.Decimal(q), json.Deterministic(true))
}

// ISO 4217 minor units; every other currency the ECB quotes uses two...
func minorUnits(currency string) int {
	switch currency {
	case "ISK", "JPY", "KRW":
		return 0
	}

	return 2
}

func (m Rounding) figures(q *big.Rat, figures int) numeric.Decimal {
	if q.Sign() == 0 {
		return numeric.FromInt(0)
	}

	rounded := m.places(q, figures-magnitude(q)).String()
	if strings.Contains(rounded, ".") {
		rounded = strings.TrimRight(strings.TrimRight(rounded, "0"), ".")
	}

	return numeric.MustParse(rounded)
}

func (m Rounding) places(q *big.Rat, places int) numeric.Decimal {
	unit := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs(places))), nil))
	if places < 0 {
		unit.Inv(unit)
	}

	units := m.integer(new(big.Rat).Mul(q, unit))
	rounded := new(big.Rat).Quo(new(big.Rat).SetInt(units), unit)

	return numeric.MustParse(rounded.FloatString(max(places, 0)))
}

func (m Rounding) integer(q *big.Rat) *big.Int {
	quotient, remainder := new(big.Int).QuoRem(q.Num(), q.Denom(), new(big.Int))

	twice := new(big.Int).Abs(remainder)
	twice.Lsh(twice, 1)
	switch twice.Cmp(q.Denom()) {
	case 0:
		if m == HalfEven && quotient.Bit(0) == 0 {
			return quotient
		}
	case -1:
		return quotient
	}

	return quotient.Add(quotient, big.NewInt(int64(q.Sign())))
}

// magnitude returns the position of q's leading digit, such as 3 for 150.6 and -4 for 0.00005...
func magnitude(q *big.Rat) int {
	q = new(big.Rat).Abs(q)

	if whole := new(big.Int).Quo(q.Num(), q.Denom()); whole.Sign() > 0 {
		return len(whole.String())
	}

	position := 0
	for tenth := big.NewRat(1, 10); q.Cmp(tenth) < 0; position-- {
		q.Mul(q, big.NewRat(10, 1))
	}

	return position
}

func exact(d numeric.Decimal) *big.Rat {
	q, _ := new(big.Rat).SetString(d.String())

	return q
}

func abs(n int) int {
	return max(n, -n)
}
