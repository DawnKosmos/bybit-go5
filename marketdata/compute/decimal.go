package compute

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Exact rational helpers for derived values (04: sums/means stay exact).
// WHY big.Rat: decimal strings are finite rationals; float64 would break
// the A5 fingerprint reproducibility contract for identical inputs.

func parseRat(canonical string) (*big.Rat, bool) {
	r, ok := new(big.Rat).SetString(canonical)
	return r, ok
}

// ratToDecimalExact renders r as a canonical decimal iff its denominator
// is of the form 2^a*5^b (always true for sums of finite decimals).
func ratToDecimalExact(r *big.Rat) (string, error) {
	den := new(big.Int).Set(r.Denom())
	a, b := 0, 0
	two, five := big.NewInt(2), big.NewInt(5)
	q, rem := new(big.Int), new(big.Int)
	for den.Cmp(big.NewInt(1)) > 0 {
		q.QuoRem(den, two, rem)
		if rem.Sign() != 0 {
			break
		}
		den.Set(q)
		a++
	}
	for den.Cmp(big.NewInt(1)) > 0 {
		q.QuoRem(den, five, rem)
		if rem.Sign() != 0 {
			break
		}
		den.Set(q)
		b++
	}
	if den.Cmp(big.NewInt(1)) != 0 {
		return "", fmt.Errorf("rational %s has no finite decimal form", r.RatString())
	}
	scale := a
	if b > scale {
		scale = b
	}
	num := new(big.Int).Set(r.Num())
	for i := a; i < scale; i++ {
		num.Mul(num, two)
	}
	for i := b; i < scale; i++ {
		num.Mul(num, five)
	}
	s := renderScaled(num, scale)
	return domain.CanonicalDecimal(s)
}

// ratToDecimal18 renders r at the project DECIMAL(38,18) scale.
// WHY rounding here is allowed: a mean over period 3 has no finite
// decimal form; scale-18 half-away-from-zero is the deterministic v1
// rule (04 SMA), unlike sums which stay exact above.
func ratToDecimal18(r *big.Rat) (string, error) {
	e18 := new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(e18))
	num, den := scaled.Num(), scaled.Denom()
	q, rem := new(big.Int), new(big.Int)
	q.QuoRem(num, den, rem) // truncates toward zero
	twice := new(big.Int).Mul(new(big.Int).Abs(rem), big.NewInt(2))
	if twice.Cmp(den) >= 0 {
		if num.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return domain.CanonicalDecimal(renderScaled(q, 18))
}

func renderScaled(scaledInt *big.Int, scale int) string {
	neg := scaledInt.Sign() < 0
	digits := new(big.Int).Abs(scaledInt).String()
	for len(digits) <= scale {
		digits = "0" + digits
	}
	s := digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
	if neg {
		s = "-" + s
	}
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}

var _ = fmt.Sprint
