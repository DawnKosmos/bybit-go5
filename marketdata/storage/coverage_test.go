package storage

// Deterministische Verträge für die getrennte Listing-Evidenz
// (Fixplan infokarte-unbekannt §3): confirmed / missing_listing /
// not_registered sind drei Fälle — ListingStart (bool) bleibt die
// kompatible Sicht (nur confirmed ist true).
import (
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

func TestListingEvidenceStates(t *testing.T) {
	s, _ := openTemp(t)

	// Nicht registriert: keine Zeile in instruments.
	if _, state, err := s.ListingEvidence("instr_spot_UNKNOWN"); err != nil || state != ListingNotRegistered {
		t.Fatalf("unknown series: state=%q err=%v want not_registered", state, err)
	}
	if _, known := s.ListingStart("instr_spot_UNKNOWN"); known {
		t.Fatal("not_registered must not read as known")
	}

	// Registriert ohne Listing: der Discovery-Pfad schreibt 0
	// (RegisterInstrument mit time.Time{} schriebe ein negatives ms).
	if err := s.RegisterDiscoveredInstruments([]app.InstrumentInfo{{
		InstrumentID: "instr_spot_ADAUSDT", Symbol: "ADAUSDT",
	}}); err != nil {
		t.Fatal(err)
	}
	if _, state, err := s.ListingEvidence("instr_spot_ADAUSDT"); err != nil || state != ListingMissing {
		t.Fatalf("registered without listing: state=%q err=%v want missing_listing", state, err)
	}

	// Bestätigtes Listing mit echter Zeit.
	listing := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := s.RegisterInstrument("instr_spot_BTCUSDT", "BTCUSDT", listing); err != nil {
		t.Fatal(err)
	}
	got, state, err := s.ListingEvidence("instr_spot_BTCUSDT")
	if err != nil || state != ListingConfirmed || !got.Equal(listing) {
		t.Fatalf("confirmed: got=%v state=%q err=%v", got, state, err)
	}
	if _, known := s.ListingStart("instr_spot_BTCUSDT"); !known {
		t.Fatal("confirmed listing must read as known")
	}
}
