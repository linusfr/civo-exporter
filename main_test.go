package main

import "testing"

func TestParsePrices(t *testing.T) {
	prices, err := parsePrices([]byte(`{"volume": 0.001, "instance-g4s.kube.medium": "0.0417"}`))
	if err != nil {
		t.Fatal(err)
	}
	if prices["volume"] != 0.001 || prices["instance-g4s.kube.medium"] != 0.0417 {
		t.Fatalf("prices = %v", prices)
	}
	if _, err := parsePrices([]byte(`{"volume": "cheap"}`)); err == nil {
		t.Fatal("non-numeric price accepted")
	}
}
