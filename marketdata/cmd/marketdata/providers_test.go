package main

import "testing"

// WHY Registry-/Dashboard-Regression: die Providerliste kommt
// ausschließlich aus capabilities_list. Dieser Test sichert, dass
// Binance.US als eigener Provider mit eigener Bars-Capability und
// eigenem Fetcher registriert ist, ohne B2-Live-PASS zu erben.
func TestRegisterProvidersInventoryAndWorkerBinding(t *testing.T) {
	reg, fetchers, discoveries, err := registerProviders("", func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, row := range reg.Inventory("", "", "") {
		got[row.ProviderID] = true
		if row.ProviderID == "binance.us" {
			if row.CapabilityID != "binance.us.spot.bars.pt1m" && row.Family != "bars" {
				continue
			}
			if row.LiveStatus != "NOT_RUN" {
				t.Fatalf("Binance.US liveStatus=%s, want NOT_RUN", row.LiveStatus)
			}
			if !row.PipelineEnabled {
				t.Fatalf("Binance.US bars capability must be pipeline-enabled: %+v", row)
			}
		}
		if row.ProviderID == "fred" && row.AccessStatus != "access_required" {
			t.Fatalf("FRED without key: %+v", row)
		}
		if row.ProviderID == "hydromancer" && (row.Status != "blocked" || row.AccessStatus != "blocked") {
			t.Fatalf("Hydromancer must be visible as blocked: %+v", row)
		}
		if row.ProviderID == "dukascopy" && (row.Status != "blocked" || row.AccessStatus != "blocked") {
			t.Fatalf("Dukascopy must be visible as blocked: %+v", row)
		}
	}
	for _, id := range []string{"bybit", "binance", "binance.us", "fred", "hydromancer", "dukascopy"} {
		if !got[id] {
			t.Fatalf("inventory missing provider %q: %v", id, got)
		}
	}
	if fetchers["binance.us"] == nil || discoveries["binance.us"] == nil {
		t.Fatal("Binance.US missing worker fetcher/discovery")
	}
	if fetchers["fred"] != nil || discoveries["fred"] != nil {
		t.Fatal("FRED must stay adapter-only (no worker fetcher)")
	}
}

func TestRegisterProvidersEnabledFilter(t *testing.T) {
	reg, fetchers, _, err := registerProviders("binance.us", func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	rows := reg.Inventory("", "", "")
	if len(rows) != 3 || rows[0].ProviderID != "binance.us" {
		t.Fatalf("filtered inventory=%+v", rows)
	}
	if len(fetchers) != 1 || fetchers["binance.us"] == nil {
		t.Fatalf("filtered fetchers=%v", fetchers)
	}
}
