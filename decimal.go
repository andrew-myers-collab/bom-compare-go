package main

import (
	"math/big"
	"strconv"
	"strings"
)

// maxExponent limits the exponent of a decimal text so that a value stays small in memory.
const maxExponent = 10000

// parseDecimal reads a finite decimal text such as "4", "-0.25", ".5", or "1e3" into an
// exact rational. It returns nil when the text is not a finite decimal number.
func parseDecimal(text string) *big.Rat {
	s := text
	neg := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	exp := 0
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		e := s[i+1:]
		digits := strings.TrimLeft(e, "+-")
		if len(e)-len(digits) > 1 || !allDigits(digits) {
			return nil
		}
		n, err := strconv.Atoi(e)
		if err != nil || n > maxExponent || n < -maxExponent {
			return nil
		}
		exp = n
		s = s[:i]
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole+frac == "" || (whole != "" && !allDigits(whole)) || (frac != "" && !allDigits(frac)) {
		return nil
	}
	if strings.Count(s, ".") > 1 {
		return nil
	}
	mant, ok := new(big.Int).SetString(whole+frac, 10)
	if !ok {
		return nil
	}
	if neg {
		mant.Neg(mant)
	}
	value := new(big.Rat).SetInt(mant)
	scale := exp - len(frac)
	if scale > 0 {
		value.Mul(value, new(big.Rat).SetInt(pow10(scale)))
	} else if scale < 0 {
		value.Quo(value, new(big.Rat).SetInt(pow10(-scale)))
	}
	return value
}

// allDigits is true for a non-empty text of ASCII digits only.
func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func pow10(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

func ratZero() *big.Rat { return new(big.Rat) }

func ratOne() *big.Rat { return big.NewRat(1, 1) }

func ratAdd(a, b *big.Rat) *big.Rat { return new(big.Rat).Add(a, b) }

func ratSub(a, b *big.Rat) *big.Rat { return new(big.Rat).Sub(a, b) }

func ratMul(a, b *big.Rat) *big.Rat { return new(big.Rat).Mul(a, b) }

// roundHalfUp gives value * 10^places, rounded half away from zero, as an integer.
func roundHalfUp(value *big.Rat, places int) *big.Int {
	num := new(big.Int).Mul(value.Num(), pow10(places))
	den := value.Denom()
	q, r := new(big.Int).QuoRem(new(big.Int).Abs(num), den, new(big.Int))
	if new(big.Int).Lsh(r, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if num.Sign() < 0 {
		q.Neg(q)
	}
	return q
}

// fixedText writes the scaled integer n with the given number of decimal places.
// A zero never gets a minus sign.
func fixedText(n *big.Int, places int) string {
	digits := new(big.Int).Abs(n).String()
	for len(digits) <= places {
		digits = "0" + digits
	}
	text := digits[:len(digits)-places] + "." + digits[len(digits)-places:]
	if n.Sign() < 0 {
		text = "-" + text
	}
	return text
}

// fmtCost prints a cost with 4 places, rounded half up.
func fmtCost(value *big.Rat) string {
	return fixedText(roundHalfUp(value, 4), 4)
}

// fmtQty prints a quantity with up to 6 places, rounded half up, with no trailing zeros.
func fmtQty(value *big.Rat) string {
	text := fixedText(roundHalfUp(value, 6), 6)
	return strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
}

func signed(text string) string {
	if strings.HasPrefix(text, "-") {
		return text
	}
	return "+" + text
}

func fmtSignedCost(value *big.Rat) string { return signed(fmtCost(value)) }

func fmtSignedQty(value *big.Rat) string { return signed(fmtQty(value)) }
