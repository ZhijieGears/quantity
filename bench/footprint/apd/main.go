package main

import (
	"github.com/cockroachdb/apd/v3"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
)

func main() {
	ctx := apd.BaseContext.WithPrecision(2100)
	ctx.Rounding = apd.RoundHalfEven
	measure.Run(func(c map[string]any) {
		if d, _, err := apd.NewFromString(measure.Str(c["value"])); err == nil {
			var out apd.Decimal
			_, _ = ctx.Quantize(&out, d, -2)
			_ = out.Text('f')
		}
	}, "round-numbers.json")
}
