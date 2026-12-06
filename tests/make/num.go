package main

import (
	"math/big"
	"strconv"
	"strings"
)

// dec is a decimal number of the contract (https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml components.schemas.Decimal): its exact value and the
// decimal places it is written with (negative for an exponent beyond its digits).
type dec struct {
	r     *big.Rat
	scale int
}

const maxExponent = 1000

// parseDec reads a number as https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml components.schemas.Decimal writes it; it gives not_a_number or out_of_range
// (an exponent beyond ±1000) instead of a number.
func parseDec(s string) (dec, string) {
	body := s
	if body != "" && (body[0] == '+' || body[0] == '-') {
		body = body[1:]
	}
	mant, exp, hasExp := strings.Cut(strings.ToLower(body), "e")
	whole, frac, _ := strings.Cut(mant, ".")
	if whole+frac == "" || !digitsOnly(whole) || !digitsOnly(frac) || strings.Count(mant, ".") > 1 {
		return dec{}, "not_a_number"
	}
	e := 0
	if hasExp {
		digits := strings.TrimLeft(exp, "+-")
		if digits == "" || !digitsOnly(digits) || len(exp)-len(digits) > 1 {
			return dec{}, "not_a_number"
		}
		n, err := strconv.Atoi(exp)
		if err != nil || n > maxExponent || n < -maxExponent {
			return dec{}, "out_of_range"
		}
		e = n
	}
	n, _ := new(big.Int).SetString("0"+whole+frac, 10)
	if s[0] == '-' {
		n.Neg(n)
	}
	scale := len(frac) - e
	return dec{r: new(big.Rat).Mul(new(big.Rat).SetInt(n), pow10(-scale)), scale: scale}, ""
}

func digitsOnly(s string) bool {
	return strings.Trim(s, "0123456789") == ""
}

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

// roundInt rounds q to an integer by a rounding mode of https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml components.schemas.RoundingMode.
func roundInt(q *big.Rat, mode string) *big.Int {
	floor := new(big.Int).Div(q.Num(), q.Denom())
	frac := new(big.Rat).Sub(q, new(big.Rat).SetInt(floor))
	if frac.Sign() == 0 {
		return floor
	}
	up := new(big.Int).Add(floor, big.NewInt(1))
	neg := q.Sign() < 0
	away, toward := up, floor
	if neg {
		away, toward = floor, up
	}
	switch mode {
	case "up":
		return away
	case "down":
		return toward
	case "ceiling":
		return up
	case "floor":
		return floor
	}
	switch frac.Cmp(big.NewRat(1, 2)) {
	case -1:
		return floor
	case 1:
		return up
	}
	switch mode {
	case "half_even":
		if floor.Bit(0) == 0 {
			return floor
		}
		return up
	case "half_up":
		return away
	case "half_down":
		return toward
	case "half_ceiling":
		return up
	case "half_floor":
		return floor
	}
	panic("rounding mode " + mode)
}

func roundAt(r *big.Rat, places int, mode string) *big.Int {
	return roundInt(new(big.Rat).Mul(r, pow10(places)), mode)
}

func format(n *big.Int, places int) string {
	if places <= 0 {
		return new(big.Int).Mul(n, pow10(-places).Num()).String()
	}
	s := new(big.Int).Abs(n).String()
	if len(s) <= places {
		s = strings.Repeat("0", places-len(s)+1) + s
	}
	s = s[:len(s)-places] + "." + s[len(s)-places:]
	if n.Sign() < 0 {
		s = "-" + s
	}
	return s
}

func exponent(r *big.Rat) int {
	a := new(big.Rat).Abs(r)
	e := len(new(big.Int).Div(a.Num(), a.Denom()).String()) - 1
	if a.Cmp(big.NewRat(1, 1)) < 0 {
		e = 0
		for p := new(big.Rat).Set(a); p.Cmp(big.NewRat(1, 1)) < 0; p.Mul(p, big.NewRat(10, 1)) {
			e--
		}
	}
	return e
}

func significantDigits(r *big.Rat, n int, mode string) (*big.Int, int) {
	places := n - 1 - exponent(r)
	q := roundAt(r, places, mode)
	if len(new(big.Int).Abs(q).String()) > n {
		places--
		q = roundAt(r, places, mode)
	}
	return q, places
}

func terminating(r *big.Rat) (string, bool) {
	d := new(big.Int).Set(r.Denom())
	places := 0
	for _, p := range []int64{2, 5} {
		n := 0
		for new(big.Int).Mod(d, big.NewInt(p)).Sign() == 0 {
			d.Div(d, big.NewInt(p))
			n++
		}
		places = max(places, n)
	}
	if d.Cmp(big.NewInt(1)) != 0 {
		return "", false
	}
	return format(roundAt(r, places, "down"), places), true
}

// opRoundNumbers: https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./numbers/round.
func opRoundNumbers(p obj, v any) obj {
	mode := str(p, "mode")
	x, prob := parseDec(asText(v))
	if inc, ok := p["increment"].(string); ok {
		d, ip := parseDec(inc)
		if ip != "" || d.r.Sign() <= 0 {
			return problem("not_a_number")
		}
		if prob != "" {
			return problem(prob)
		}
		q := roundInt(new(big.Rat).Quo(x.r, d.r), mode)
		places := max(d.scale, 0)
		return obj{"number": format(roundAt(new(big.Rat).Mul(new(big.Rat).SetInt(q), d.r), places, "down"), places)}
	}
	if prob != "" {
		return problem(prob)
	}
	if n, ok := integer(p, "significant"); ok {
		if x.r.Sign() == 0 {
			places := max(x.scale, 0)
			return obj{"number": format(big.NewInt(0), places)}
		}
		q, places := significantDigits(x.r, n, mode)
		return obj{"number": format(q, places)}
	}
	places, _ := integer(p, "places")
	return obj{"number": format(roundAt(x.r, places, mode), places)}
}
