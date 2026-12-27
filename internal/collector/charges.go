package collector

import (
	"time"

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

func chargeMetrics(c API, prices Prices, currency string, now time.Time) ([]prometheus.Metric, error) {
	var out []prometheus.Metric
	unpriced := map[string]bool{}
	for period, span := range periods(now) {
		charges, err := c.ListCharges(span[0], span[1])
		if err != nil {
			return nil, wrap("list charges for "+period, err)
		}
		hours, gbHours := map[string]float64{}, map[string]float64{}
		for _, ch := range charges {
			hours[ch.Code] += float64(ch.NumHours)
			gbHours[ch.Code] += float64(ch.NumHours * ch.SizeGigabytes)
		}
		for code, h := range hours {
			out = append(out, gauge(chargeHours, h, period, code))
			if gbHours[code] > 0 {
				out = append(out, gauge(chargeGigabyteHours, gbHours[code], period, code))
			}
			price, ok := prices[code]
			if !ok {
				unpriced[code] = true
				continue
			}
			units := h
			if gbHours[code] > 0 {
				units = gbHours[code]
			}
			out = append(out, gauge(chargeCost, units*price, period, code, currency))
		}
	}
	if len(prices) > 0 {
		for code := range unpriced {
			out = append(out, gauge(chargeUnpriced, 1, code))
		}
	}
	return out, nil
}
