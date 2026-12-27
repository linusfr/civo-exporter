package collector

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/civo/civogo"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestPeriods(t *testing.T) {
	now := time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)
	p := periods(now)
	feb := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	mar := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	if p["current"] != [2]time.Time{mar, now} {
		t.Errorf("current = %v", p["current"])
	}
	if p["previous"] != [2]time.Time{feb, mar} {
		t.Errorf("previous = %v", p["previous"])
	}
	// 30.5 days into March is past the end of February: the comparison stops at the end of the month.
	if p["previous_to_date"] != [2]time.Time{feb, mar} {
		t.Errorf("previous_to_date = %v", p["previous_to_date"])
	}

	mid := periods(time.Date(2026, 3, 10, 6, 0, 0, 0, time.UTC))["previous_to_date"]
	if want := time.Date(2026, 2, 10, 6, 0, 0, 0, time.UTC); mid[1] != want {
		t.Errorf("previous_to_date end = %v, want %v", mid[1], want)
	}
}

func TestChargeCost(t *testing.T) {
	now := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	api := account()
	api.charges = map[time.Time][]civogo.Charge{
		periods(now)["current"][0]: {
			{Code: "instance-g4s.kube.medium", NumHours: 100},
			{Code: "instance-g4s.kube.medium", NumHours: 50},
			{Code: "volume", NumHours: 10, SizeGigabytes: 20},
			{Code: "loadbalancer", NumHours: 5},
		},
	}
	metrics, err := chargeMetrics(api, Prices{"instance-g4s.kube.medium": 0.1, "volume": 0.001}, "USD", chargeHistory{}, now)
	if err != nil {
		t.Fatal(err)
	}
	e := constMetrics(metrics)
	want := `
# HELP civo_charge_cost Estimated cost of this code in the period, from the configured price table.
# TYPE civo_charge_cost gauge
civo_charge_cost{code="instance-g4s.kube.medium",currency="USD",period="current"} 15
civo_charge_cost{code="volume",currency="USD",period="current"} 0.2
# HELP civo_charge_unpriced 1 for a charge code the price table has no price for; its cost is missing from civo_charge_cost.
# TYPE civo_charge_unpriced gauge
civo_charge_unpriced{code="loadbalancer"} 1
# HELP civo_charge_gigabyte_hours Gigabyte-hours Civo charges for sized resources (volumes) of this code in the period.
# TYPE civo_charge_gigabyte_hours gauge
civo_charge_gigabyte_hours{code="volume",period="current"} 200
`
	if err := testutil.CollectAndCompare(e, strings.NewReader(want),
		"civo_charge_cost", "civo_charge_unpriced", "civo_charge_gigabyte_hours"); err != nil {
		t.Fatal(err)
	}
}

func TestChargesNotDefault(t *testing.T) {
	e := newExporter(account())
	e.Refresh()
	if n := testutil.CollectAndCount(e, "civo_charge_hours"); n != 0 {
		t.Fatalf("charges collected without being named: %d series", n)
	}
}

func TestChargeMonthCost(t *testing.T) {
	now := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	api := account()
	api.charges = map[time.Time][]civogo.Charge{
		time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC):  {{Code: "loadbalancer", NumHours: 100}},
		time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC): {{Code: "loadbalancer", NumHours: 700}, {Code: "volume", NumHours: 10}},
	}
	history := chargeHistory{}
	metrics, err := chargeMetrics(api, Prices{"loadbalancer": 0.01}, "EUR", history, now)
	if err != nil {
		t.Fatal(err)
	}
	want := `
# HELP civo_charge_month_cost Estimated cost of this code in a calendar month (YYYY-MM), this month so far included, from the configured price table.
# TYPE civo_charge_month_cost gauge
civo_charge_month_cost{code="loadbalancer",currency="EUR",month="2025-12"} 7
civo_charge_month_cost{code="loadbalancer",currency="EUR",month="2026-03"} 1
`
	if err := testutil.CollectAndCompare(constMetrics(metrics), strings.NewReader(want), "civo_charge_month_cost"); err != nil {
		t.Fatal(err)
	}
	if len(history) != historyMonths-1 {
		t.Errorf("history holds %d closed months, want %d", len(history), historyMonths-1)
	}
}

func TestChargeTaxRate(t *testing.T) {
	api := account()
	e, err := New(map[string]API{"FRA1": api}, Config{Regions: []string{"FRA1"}, Collectors: []string{"charges"}, TaxRate: 0.19}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	e.Refresh()
	want := `
# HELP civo_charge_tax_rate Tax on top of civo_charge_cost and civo_charge_month_cost, which are net (0.19 for 19 % VAT).
# TYPE civo_charge_tax_rate gauge
civo_charge_tax_rate 0.19
`
	if err := testutil.CollectAndCompare(e, strings.NewReader(want), "civo_charge_tax_rate"); err != nil {
		t.Fatal(err)
	}
}
