package collector

import (
	"time"

	"github.com/civo/civogo"
	"github.com/prometheus/client_golang/prometheus"
)

// Prices maps a Civo charge code (e.g. "instance-g4s.kube.medium", "volume") to its price per hour, or per
// gigabyte-hour for charges Civo reports with a size. Civo's API reports usage only, never money.
type Prices map[string]float64

var (
	chargeHours = prometheus.NewDesc("civo_charge_hours",
		"Hours Civo charges for resources of this code in the period, summed over resources.", []string{"period", "code"}, nil)
	chargeGigabyteHours = prometheus.NewDesc("civo_charge_gigabyte_hours",
		"Gigabyte-hours Civo charges for sized resources (volumes) of this code in the period.", []string{"period", "code"}, nil)
	chargeCost = prometheus.NewDesc("civo_charge_cost",
		"Estimated cost of this code in the period, from the configured price table.", []string{"period", "code", "currency"}, nil)
	chargeMonthCost = prometheus.NewDesc("civo_charge_month_cost",
		"Estimated cost of this code in a calendar month (YYYY-MM), this month so far included, from the configured price table.",
		[]string{"month", "code", "currency"}, nil)
	chargeTaxRate = prometheus.NewDesc("civo_charge_tax_rate",
		"Tax on top of civo_charge_cost and civo_charge_month_cost, which are net (0.19 for 19 % VAT).", nil, nil)
	chargeUnpriced = prometheus.NewDesc("civo_charge_unpriced",
		"1 for a charge code the price table has no price for; its cost is missing from civo_charge_cost.", []string{"code"}, nil)
)

// periods are compared month to month: "current" is this month so far, "previous_to_date" the same stretch of last
// month, so the two are comparable on any day; "previous" is last month in full.
func periods(now time.Time) map[string][2]time.Time {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	prevStart := start.AddDate(0, -1, 0)
	prevToDate := prevStart.Add(now.Sub(start))
	if prevToDate.After(start) {
		prevToDate = start
	}
	return map[string][2]time.Time{
		"current":          {start, now},
		"previous_to_date": {prevStart, prevToDate},
		"previous":         {prevStart, start},
	}
}

// historyMonths is how many calendar months civo_charge_month_cost covers, this one included.
const historyMonths = 12

type usage struct{ hours, gbHours map[string]float64 }

func sumUsage(charges []civogo.Charge) usage {
	u := usage{map[string]float64{}, map[string]float64{}}
	for _, ch := range charges {
		u.hours[ch.Code] += float64(ch.NumHours)
		u.gbHours[ch.Code] += float64(ch.NumHours * ch.SizeGigabytes)
	}
	return u
}

// units is what a code is priced by: gigabyte-hours for sized resources, hours otherwise.
func (u usage) units(code string) float64 {
	if u.gbHours[code] > 0 {
		return u.gbHours[code]
	}
	return u.hours[code]
}

// chargeHistory keeps the usage of closed months, which Civo no longer changes, so each is read only once.
type chargeHistory map[time.Time]usage

func chargeMetrics(c API, prices Prices, currency string, history chargeHistory, now time.Time) ([]prometheus.Metric, error) {
	var out []prometheus.Metric
	unpriced := map[string]bool{}
	spans := periods(now)
	var current usage
	for period, span := range spans {
		charges, err := c.ListCharges(span[0], span[1])
		if err != nil {
			return nil, wrap("list charges for "+period, err)
		}
		u := sumUsage(charges)
		if period == "current" {
			current = u
		}
		for code, h := range u.hours {
			out = append(out, gauge(chargeHours, h, period, code))
			if u.gbHours[code] > 0 {
				out = append(out, gauge(chargeGigabyteHours, u.gbHours[code], period, code))
			}
			price, ok := prices[code]
			if !ok {
				unpriced[code] = true
				continue
			}
			out = append(out, gauge(chargeCost, u.units(code)*price, period, code, currency))
		}
	}
	if len(prices) > 0 {
		for code := range unpriced {
			out = append(out, gauge(chargeUnpriced, 1, code))
		}
		start := spans["current"][0]
		for i := range historyMonths {
			month := start.AddDate(0, -i, 0)
			u, ok := current, i == 0
			if !ok {
				u, ok = history[month]
			}
			if !ok {
				charges, err := c.ListCharges(month, month.AddDate(0, 1, 0))
				if err != nil {
					return nil, wrap("list charges for "+month.Format("2006-01"), err)
				}
				u = sumUsage(charges)
				history[month] = u
			}
			for code := range u.hours {
				if price, ok := prices[code]; ok {
					out = append(out, gauge(chargeMonthCost, u.units(code)*price, month.Format("2006-01"), code, currency))
				}
			}
		}
	}
	return out, nil
}
