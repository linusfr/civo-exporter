package collector

import "testing"

func TestListPrices(t *testing.T) {
	p := ListPrices("FRA1")
	for _, code := range []string{"volume", "objectstore", "loadbalancer", "kube-node-g4s.kube.medium"} {
		if p[code] <= 0 {
			t.Errorf("no list price for %s in fra1", code)
		}
	}
	if n := len(ListPrices("nowhere")); n != 0 {
		t.Errorf("unknown region has %d prices", n)
	}
}
