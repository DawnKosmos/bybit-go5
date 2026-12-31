package domain

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// WHY: IDs sind opak (02-daten.md "Speicher"): Der Pfad-/SQL-/URL-Inhalt
// darf nie aus einer ID abgeleitet werden. Leere und beliebig lange IDs
// wuerden diese Grenze beim Validieren aushoehlen.
const MaxIDLen = 128

func ValidID(id string) bool {
	if id == "" || len(id) > MaxIDLen {
		return false
	}
	for _, r := range id {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

func RequireID(field, id string) error {
	if !ValidID(id) {
		return InvalidInput(field, "id must be a non-empty opaque string")
	}
	return nil
}

// NewID erzeugt eine zufaellige opake ID mit lesbarer Art-Praefix.
// WHY Praefix: Diagnose ohne Inhaltsableitung; der zufaellige Teil tragt
// keine Semantik (kein Zeit-/Akteur-/Pfadanteil).
func NewID(kind string) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // Kryptozufall fehlt: keine schwache ID ausweichen (fail-closed).
	}
	return kind + "_" + hex.EncodeToString(b[:])
}

// IsIDOfKind reports whether id belongs to the expected kind namespace.
func IsIDOfKind(id, kind string) bool {
	return strings.HasPrefix(id, kind+"_") && ValidID(id)
}
