package main

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// Decimal numbers, rounding modes and the written form of results, shared by every operation.

// decimalSyntax is the number syntax of the contract (info.description and components.schemas.Decimal): an optional
// sign, digits with an optional decimal point, and an optional exponent. ".5" and "5." are digits with a decimal
// point, so both are read.
var decimalSyntax = regexp.MustCompile(`^([+-]?)(\d+\.?\d*|\.\d+)(?:[eE]([+-]?\d+))?$`)

// decimal is a parsed decimal number: its exact value and the decimal places it is written with (digits after the
// point less the exponent; negative for 1.5E3).
type decimal struct {
	value  *big.Rat
	places int
}

// parseDecimal reads a contract Decimal. The problem is not_a_number when the text is not one, out_of_range when its
// exponent is beyond ±1000 (components.schemas.Decimal).
func parseDecimal(s string) (decimal, string) {
	m := decimalSyntax.FindStringSubmatch(s)
	if m == nil {
		return decimal{}, "not_a_number"
	}
	exp := 0
	if m[3] != "" {
		digits := strings.TrimLeft(strings.TrimLeft(m[3], "+-"), "0")
		if len(digits) > 5 {
			return decimal{}, "out_of_range"
		}
		e, _ := strconv.Atoi(strings.TrimPrefix(m[3], "+"))
		if e > 1000 || e < -1000 {
			return decimal{}, "out_of_range"
		}
		exp = e
	}
	intPart, frac, _ := strings.Cut(m[2], ".")
	v, _ := new(big.Int).SetString("0"+intPart+frac, 10)
	r := new(big.Rat).SetInt(v)
	r.Mul(r, pow10(exp-len(frac)))
	if m[1] == "-" {
		r.Neg(r)
	}
	return decimal{value: r, places: len(frac) - exp}, ""
}

// pow10 is 10^n as an exact rational, n of either sign.
func pow10(n int) *big.Rat {
	p := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs(n))), nil)
	if n < 0 {
		return new(big.Rat).SetFrac(big.NewInt(1), p)
	}
	return new(big.Rat).SetInt(p)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

var modes = map[string]bool{"half_even": true, "half_up": true, "half_down": true, "half_ceiling": true,
	"half_floor": true, "up": true, "down": true, "ceiling": true, "floor": true}

// roundToInteger rounds x to an integer by the modes of components.schemas.RoundingMode: half_even is ISO 80000-1
// annex B rule A and GB/T 8170-2008 3.1 (四舍六入五成双); half_up is rule B, a tie away from zero, negative numbers by
// their absolute value (GB/T 8170-2008 3.3.3 example); the directed modes are those of java.math.RoundingMode.
func roundToInteger(x *big.Rat, mode string) *big.Int {
	floor := new(big.Int).Div(x.Num(), x.Denom()) // Euclidean division: floor for a positive denominator
	frac := new(big.Rat).Sub(x, new(big.Rat).SetInt(floor))
	if frac.Sign() == 0 {
		return floor
	}
	ceil := new(big.Int).Add(floor, big.NewInt(1))
	negative := x.Sign() < 0
	towardZero, awayFromZero := floor, ceil
	if negative {
		towardZero, awayFromZero = ceil, floor
	}
	switch mode {
	case "floor":
		return floor
	case "ceiling":
		return ceil
	case "down":
		return towardZero
	case "up":
		return awayFromZero
	}
	switch frac.Cmp(big.NewRat(1, 2)) {
	case -1:
		return floor
	case 1:
		return ceil
	}
	switch mode {
	case "half_up":
		return awayFromZero
	case "half_down":
		return towardZero
	case "half_ceiling":
		return ceil
	case "half_floor":
		return floor
	}
	if floor.Bit(0) == 0 { // half_even: the even neighbour
		return floor
	}
	return ceil
}

// roundTo rounds x to a multiple of the interval q by the mode: x/q rounded to an integer and multiplied back
// (contract roundNumbers; GB/T 8170-2008 3.3 for the 0.5 and 0.2 units).
func roundTo(x, q *big.Rat, mode string) *big.Rat {
	n := roundToInteger(new(big.Rat).Quo(x, q), mode)
	return new(big.Rat).Mul(new(big.Rat).SetInt(n), q)
}

// magnitude is the exponent e with 10^e <= |x| < 10^(e+1), for x not zero.
func magnitude(x *big.Rat) int {
	a := new(big.Rat).Abs(x)
	e := len(new(big.Int).Div(a.Num(), a.Denom()).String()) - 1
	if a.Cmp(big.NewRat(1, 1)) < 0 {
		e = -1
		for new(big.Rat).Mul(a, pow10(-e)).Cmp(big.NewRat(1, 1)) < 0 {
			e--
		}
	}
	return e
}

// roundSignificant rounds x to sig significant digits and gives the decimal places the digits reach. When rounding
// carries into a new leading digit (999.96 to 4 digits is 1000), the result keeps sig digits, so it reaches one place
// less (ISO 80000-1 annex B counts the significant digits of the rounded value). Zero has no significant digit and
// keeps the places it was written with (zeroPlaces).
func roundSignificant(x *big.Rat, sig int, mode string, zeroPlaces int) (*big.Rat, int) {
	if x.Sign() == 0 {
		return new(big.Rat), zeroPlaces
	}
	e := magnitude(x)
	places := sig - 1 - e
	r := roundTo(x, pow10(-places), mode)
	if r.Sign() != 0 && magnitude(r) > e {
		places--
	}
	return r, places
}

// format writes x, a multiple of 10^-places, with max(0, places) decimal places and no exponent; a zero never carries
// a minus sign (contract info.description).
func format(x *big.Rat, places int) string {
	if places < 0 {
		places = 0
	}
	scaled := new(big.Rat).Mul(x, pow10(places))
	if !scaled.IsInt() {
		panic("format: " + x.RatString() + " has more than " + strconv.Itoa(places) + " places")
	}
	n := new(big.Int).Set(scaled.Num())
	sign := ""
	if n.Sign() < 0 {
		sign = "-"
		n.Neg(n)
	}
	digits := n.String()
	if places == 0 {
		return sign + digits
	}
	for len(digits) <= places {
		digits = "0" + digits
	}
	return sign + digits[:len(digits)-places] + "." + digits[len(digits)-places:]
}

// terminatingPlaces gives the decimal places of x's finite decimal expansion, or false when it does not end
// (the reduced denominator has a prime factor other than 2 and 5).
func terminatingPlaces(x *big.Rat) (int, bool) {
	d := new(big.Int).Set(x.Denom())
	twos, fives := 0, 0
	two, five, zero := big.NewInt(2), big.NewInt(5), big.NewInt(0)
	m := new(big.Int)
	for new(big.Int).DivMod(d, two, m); m.Cmp(zero) == 0; new(big.Int).DivMod(d, two, m) {
		d.Quo(d, two)
		twos++
	}
	for new(big.Int).DivMod(d, five, m); m.Cmp(zero) == 0; new(big.Int).DivMod(d, five, m) {
		d.Quo(d, five)
		fives++
	}
	if d.Cmp(big.NewInt(1)) != 0 {
		return 0, false
	}
	return max(twos, fives), true
}
