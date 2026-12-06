// Package shopspring rounds numbers (roundNumbers) with shopspring/decimal v1.6.0, which has six of the nine modes
// (no half_down, half_ceiling or half_floor).
package shopspring

import (
	"github.com/shopspring/decimal"

	"github.com/ZhijieGears/quantity/bench/kit"
)

var modes = map[string]func(d decimal.Decimal, places int32) decimal.Decimal{
	"half_up": decimal.Decimal.Round, "half_even": decimal.Decimal.RoundBank, "ceiling": decimal.Decimal.RoundCeil,
	"floor": decimal.Decimal.RoundFloor, "up": decimal.Decimal.RoundUp, "down": decimal.Decimal.RoundDown,
}

func Round(in any) any {
	c := kit.Case(in)
	round, ok := modes[kit.Param(c, "mode")]
	if !ok {
		return kit.Unsupported
	}
	d, err := decimal.NewFromString(kit.Value(c))
	if err != nil {
		return kit.Problem("not_a_number")
	}
	places, _ := kit.Int(c, "places")
	significant, _ := kit.Int(c, "significant")
	if inc, ok := kit.Params(c)["increment"].(string); ok {
		i, err := decimal.NewFromString(inc)
		if err != nil || i.Sign() <= 0 {
			return kit.Problem("not_a_number")
		}
		return kit.PositiveZero(round(d.Div(i), 0).Mul(i).StringFixed(max(-i.Exponent(), 0)))
	}
	if significant > 0 {
		p := int32(significant - int(d.NumDigits()) - int(d.Exponent()))
		if d.IsZero() {
			p = max(-d.Exponent(), 0)
		}
		return kit.PositiveZero(round(d, p).StringFixed(max(p, 0)))
	}
	return kit.PositiveZero(round(d, int32(places)).StringFixed(int32(max(places, 0))))
}
