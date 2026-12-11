package ecb

import (
	"errors"
	"strings"
	"testing"

	"go.laravel.com/numeric"
)

const feed = `<?xml version="1.0" encoding="UTF-8"?>
<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
	<Cube>
		<Cube time="2024-12-04">
			<Cube currency="USD" rate="1.0534"/>
			<Cube currency="JPY" rate="158.23"/>
			<Cube currency="GBP" rate="0.8345"/>
		</Cube>
	</Cube>
</gesmes:Envelope>`

func TestTheFeedParsesIntoEuroRates(t *testing.T) {
	t.Parallel()

	rates, err := Parse([]byte(feed))
	if err != nil {
		t.Fatal(err)
	}

	if rates.Date.String() != "2024-12-04" || rates.Base != "EUR" || len(rates.Rates) != 3 {
		t.Fatalf("parsed %+v", rates)
	}
	if !rates.Rates["USD"].Equal(numeric.MustParse("1.0534")) || !rates.Rates["JPY"].Equal(numeric.MustParse("158.23")) {
		t.Errorf("parsed rates %v", rates.Rates)
	}
	if _, ok := rates.Rates["EUR"]; ok {
		t.Error("the base is quoted against itself")
	}
}

func TestAFeedWithABadDateIsRejected(t *testing.T) {
	t.Parallel()

	_, err := Parse([]byte(strings.Replace(feed, "2024-12-04", "04/12/2024", 1)))

	if _, ok := errors.AsType[*DateError](err); !ok {
		t.Errorf("got %v, want a DateError", err)
	}
}

func TestAFeedWithABadRateIsRejected(t *testing.T) {
	t.Parallel()

	_, err := Parse([]byte(strings.Replace(feed, "1.0534", "0", 1)))

	if invalid, ok := errors.AsType[*RateError](err); !ok || invalid.Currency != "USD" {
		t.Errorf("got %v, want a RateError for USD", err)
	}
}

func TestAFeedThatIsntXMLIsRejected(t *testing.T) {
	t.Parallel()

	if _, err := Parse([]byte("<html>")); err == nil {
		t.Error("parsed a feed that isn't XML")
	}
}
