// Package govalues rounds numbers (roundNumbers) with govalues/decimal v0.1.36, which has four modes and at most 19
// digits.
package govalues

import (
	"github.com/govalues/decimal"

	"github.com/ZhijieGears/quantity/bench/kit"
)

var modes = map[string]func(d decimal.Decimal, scale int) decimal.Decimal{
	"half_even": decimal.Decimal.Round, "ceiling": decimal.Decimal.Ceil, "floor": decimal.Decimal.Floor,
	"down": decimal.Decimal.Trunc,
}

func Round(in any) any {
	c := kit.Case(in)
	round, ok := modes[kit.Param(c, "mode")]
	if !ok {
		return kit.Unsupported
	}
	d, err := decimal.Parse(kit.Value(c))
	if err != nil {
		return kit.Problem("not_a_number")
	}
	places, _ := kit.Int(c, "places")
	significant, _ := kit.Int(c, "significant")
	if inc, ok := kit.Params(c)["increment"].(string); ok {
		i, err := decimal.Parse(inc)
		if err != nil || !i.IsPos() {
			return kit.Problem("not_a_number")
		}
		q, err := d.Quo(i)
		if err != nil {
			return kit.Unsupported
		}
		out, err := round(q, 0).Mul(i)
		if err != nil {
			return kit.Unsupported
		}
		return kit.PositiveZero(round(out, i.Scale()).Pad(i.Scale()).String())
	}
	if significant > 0 {
		p := significant - d.Prec() + d.Scale()
		if d.IsZero() {
			p = d.Scale()
		}
		if p < 0 {
			return kit.Unsupported
		}
		return kit.PositiveZero(round(d, p).Pad(p).String())
	}
	if places < 0 {
		return kit.Unsupported
	}
	return kit.PositiveZero(round(d, places).Pad(places).String())
}
