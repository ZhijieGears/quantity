// Package apd rounds numbers (roundNumbers) with cockroachdb/apd v3.2.3, which has seven of the nine modes (no
// half_ceiling or half_floor).
package apd

import (
	"github.com/cockroachdb/apd/v3"

	"github.com/ZhijieGears/quantity/bench/kit"
)

var modes = map[string]apd.Rounder{
	"half_even": apd.RoundHalfEven, "half_up": apd.RoundHalfUp, "half_down": apd.RoundHalfDown, "up": apd.RoundUp,
	"down": apd.RoundDown, "ceiling": apd.RoundCeiling, "floor": apd.RoundFloor,
}

func Round(in any) any {
	c := kit.Case(in)
	rounder, ok := modes[kit.Param(c, "mode")]
	if !ok {
		return kit.Unsupported
	}
	ctx := apd.BaseContext.WithPrecision(2100)
	ctx.Rounding = rounder
	d, _, err := apd.NewFromString(kit.Value(c))
	if err != nil {
		return kit.Problem("not_a_number")
	}
	places, _ := kit.Int(c, "places")
	significant, _ := kit.Int(c, "significant")
	var out apd.Decimal
	if inc, ok := kit.Params(c)["increment"].(string); ok {
		i, _, err := apd.NewFromString(inc)
		if err != nil || i.Sign() <= 0 {
			return kit.Problem("not_a_number")
		}
		var q apd.Decimal
		_, _ = ctx.Quo(&q, d, i)
		_, _ = ctx.Quantize(&q, &q, 0)
		_, _ = ctx.Mul(&out, &q, i)
		_, _ = ctx.Quantize(&out, &out, min(i.Exponent, 0))
	} else if significant > 0 {
		sc := ctx.WithPrecision(uint32(significant))
		_, _ = sc.Round(&out, d)
	} else {
		_, _ = ctx.Quantize(&out, d, int32(-places))
	}
	return kit.PositiveZero(out.Text('f'))
}
