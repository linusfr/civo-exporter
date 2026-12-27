package collector

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// prices.json holds Civo's list prices per region, as scripts/prices.py reads them from civo.com/pricing.
//
//go:embed prices.json
var listPrices []byte

// ListPrices returns Civo's list prices for a region, or an empty table for a region the page did not list.
// /v2/charges does not say which region a charge is from, so one region's table prices the whole account.
func ListPrices(region string) Prices {
	var tables map[string]Prices
	if err := json.Unmarshal(listPrices, &tables); err != nil {
		panic("embedded prices.json: " + err.Error())
	}
	if t := tables[strings.ToLower(region)]; t != nil {
		return t
	}
	return Prices{}
}
