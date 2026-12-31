package domain

import (
	"math/big"
	"regexp"
	"strings"
)

// WHY: Preise/Mengen sind exakte Dezimalstrings an der API (02-daten.md);
// Binärfloat wuerde Rundung erzeugen. Kanonische Form: keine fuehrenden
// Nullen (ausser "0"), keine trailing Nullen im Bruchteil, "-0" -> "0".
// Ueberlauf einer spaeteren Skala bleibt Rohwert; hier wird nie gerundet.
var decimalRE = regexp.MustCompile(`^-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?$`)

// CanonicalDecimal validates s and returns its canonical decimal string.
func CanonicalDecimal(s string) (string, error) {
	if !decimalRE.MatchString(s) {
		return "", InvalidInput("decimal", "not an exact decimal string: "+s)
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	exp := 0
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		e, err := parseExp(s[i+1:])
		if err != nil {
			return "", InvalidInput("decimal", "bad exponent: "+s)
		}
		exp = e
		s = s[:i]
	}
	intPart, fracPart := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, fracPart = s[:i], s[i+1:]
	}
	digits := strings.TrimLeft(intPart+fracPart, "0")
	if digits == "" {
		return "0", nil // -0, 0.00, 0e5 -> 0 (Vorzeichen-überlauf nie behalten)
	}
	scale := len(fracPart) - exp // Wert = digits * 10^-scale
	return renderDecimal(digits, scale, neg), nil
}

func parseExp(s string) (int, error) {
	negExp := false
	if strings.HasPrefix(s, "+") {
		s = s[1:]
	} else if strings.HasPrefix(s, "-") {
		negExp = true
		s = s[1:]
	}
	if s == "" || len(s) > 6 {
		return 0, errBadExp
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errBadExp
		}
		n = n*10 + int(c-'0')
	}
	if negExp {
		n = -n
	}
	return n, nil
}

var errBadExp = InvalidInput("decimal", "bad exponent")

func renderDecimal(digits string, scale int, neg bool) string {
	var out string
	switch {
	case scale <= 0:
		out = digits + strings.Repeat("0", -scale)
	case len(digits) > scale:
		out = digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
	default:
		out = "0." + strings.Repeat("0", scale-len(digits)) + digits
	}
	if i := strings.IndexByte(out, '.'); i >= 0 {
		out = strings.TrimRight(out, "0")
		out = strings.TrimSuffix(out, ".")
	}
	if neg {
		return "-" + out
	}
	return out
}

func ratOf(canonical string) *big.Rat {
	r, ok := new(big.Rat).SetString(canonical)
	if !ok {
		return nil
	}
	return r
}

// CompareDecimal compares two decimal strings exactly; both must be valid.
func CompareDecimal(a, b string) (int, error) {
	ca, err := CanonicalDecimal(a)
	if err != nil {
		return 0, err
	}
	cb, err := CanonicalDecimal(b)
	if err != nil {
		return 0, err
	}
	return ratOf(ca).Cmp(ratOf(cb)), nil
}

func DecimalGE(a, b string) bool {
	c, err := CompareDecimal(a, b)
	return err == nil && c >= 0
}

func DecimalLE(a, b string) bool {
	c, err := CompareDecimal(a, b)
	return err == nil && c <= 0
}
