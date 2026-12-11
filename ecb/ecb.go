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

	"app/currency"
)

// DailyURL is the European Central Bank's daily reference rates feed.
const DailyURL = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"

// Client fetches the European Central Bank's reference rates.
type Client struct {
	url  string
	http *httpclient.Client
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

// New builds a client for the feed at url. The template starts from an httpclient function, so tests can fake its requests...
func New(url string) *Client {
	return &Client{
		url: url,
		http: httpclient.Timeout(4*time.Second).
			Retry(3, 200*time.Millisecond, 400*time.Millisecond).
			TotalTimeout(15 * time.Second).
			EnsureSuccessful(),
	}
}

func (c *Client) Latest(ctx context.Context) (currency.Rates, error) {
	res, err := c.http.Get(ctx, c.url)
	if err != nil {
		return currency.Rates{}, fmt.Errorf("fetching the ECB feed: %w", err)
	}

	return Parse(res.Body)
}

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
