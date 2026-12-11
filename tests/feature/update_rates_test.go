package feature_test

import (
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/numeric"

	"app/currency"
	"app/tests"
)

const feed = `<?xml version="1.0" encoding="UTF-8"?>
<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
	<Cube>
		<Cube time="2024-12-04">
			<Cube currency="USD" rate="1.0534"/>
			<Cube currency="JPY" rate="158.23"/>
		</Cube>
	</Cube>
</gesmes:Envelope>`

func TestTheCommandStoresTheECBRates(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	ecb := httpclienttest.New(client).
		Respond("ecb.europa.eu/*", httpclienttest.Text(feed)).
		PreventStrayRequests()

	client.Command("rates:update").
		AssertSuccessful().
		AssertErrorOutputContains("Stored 2 exchange rates for 2024-12-04.")

	ecb.AssertSentCount(1)

	rates, ok, err := currency.Cached(client.Context())
	if err != nil || !ok {
		t.Fatalf("the rates weren't stored (%v)", err)
	}
	if rates.Base != "EUR" || !rates.Rates["USD"].Equal(numeric.MustParse("1.0534")) {
		t.Errorf("stored %+v", rates)
	}
}

func TestTheCommandFailsWhenTheECBIsDown(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	httpclienttest.New(client).Respond("ecb.europa.eu/*", httpclienttest.Status(503))

	client.Command("rates:update").AssertFailed()

	if _, ok, _ := currency.Cached(client.Context()); ok {
		t.Error("rates were stored")
	}
}

func TestTheCommandRetriesATransientECBFailure(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	ecb := httpclienttest.New(client).Respond("ecb.europa.eu/*", httpclienttest.NewSequence(
		httpclienttest.Status(500),
		httpclienttest.Text(feed),
	))

	client.Command("rates:update").AssertSuccessful()

	ecb.AssertSentCount(2)
	if _, ok, _ := currency.Cached(client.Context()); !ok {
		t.Error("the rates weren't stored")
	}
}

func TestTheCommandGivesUpAfterRepeatedECBFailures(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	ecb := httpclienttest.New(client).Respond("ecb.europa.eu/*", httpclienttest.Status(503))

	client.Command("rates:update").AssertFailed()

	ecb.AssertSentCount(3)
}

func TestRatesAreUpdatedHourly(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Command("schedule:list --json").
		AssertSuccessful().
		AssertOutputContains("rates:update").
		AssertOutputContains("0 * * * *")
}
