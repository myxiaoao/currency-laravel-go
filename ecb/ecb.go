package ecb

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"go.laravel.com/numeric"

	"app/support/currency"
)

// DailyURL is the European Central Bank's daily reference rates feed.
const DailyURL = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"

// Feed fetches the European Central Bank's reference rates.
type Feed struct {
	URL string
}

// A DateError means the feed's date isn't a calendar date.
type DateError struct {
	Date string
}

func (e *DateError) Error() string {
	return fmt.Sprintf("the ECB feed has an invalid date %q", e.Date)
}

// A RateError means the feed quotes a currency at a rate that isn't a positive decimal.
type RateError struct {
	Currency string
	Rate     string
}

func (e *RateError) Error() string {
	return fmt.Sprintf("the ECB feed has an invalid rate %q for %s", e.Rate, e.Currency)
}

// Latest fetches the most recent day's rates, quoted against the euro.
func (f Feed) Latest(ctx context.Context) (currency.Rates, error) {
	res, err := httpclient.Timeout(4*time.Second).
		Retry(3, 200*time.Millisecond, 400*time.Millisecond).
		TotalTimeout(15*time.Second).
		EnsureSuccessful().
		Get(ctx, f.URL)
	if err != nil {
		return currency.Rates{}, err
	}

	return Parse(res.Body)
}

// Parse reads the rates from the feed's XML.
func Parse(feed []byte) (currency.Rates, error) {
	var envelope struct {
		Day struct {
			Time   string `xml:"time,attr"`
			Quotes []struct {
				Currency string `xml:"currency,attr"`
				Rate     string `xml:"rate,attr"`
			} `xml:"Cube"`
		} `xml:"Cube>Cube"`
	}
	if err := xml.Unmarshal(feed, &envelope); err != nil {
		return currency.Rates{}, fmt.Errorf("the ECB feed isn't valid XML: %w", err)
	}

	day, err := date.Parse(envelope.Day.Time)
	if err != nil {
		return currency.Rates{}, &DateError{Date: envelope.Day.Time}
	}

	rates := currency.Rates{Date: day, Base: "EUR", Rates: currency.Quotes{}}
	for _, quote := range envelope.Day.Quotes {
		rate, err := numeric.Parse(quote.Rate)
		if err != nil || rate.Sign() <= 0 {
			return currency.Rates{}, &RateError{Currency: quote.Currency, Rate: quote.Rate}
		}

		rates.Rates[strings.ToUpper(quote.Currency)] = rate
	}

	return rates, nil
}
