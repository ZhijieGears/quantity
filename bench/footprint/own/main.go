package main

import (
	"github.com/ZhijieGears/quantity/gen"
	"github.com/ZhijieGears/quantity/ops"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
	"github.com/ZhijieGears/quantity/bench/tables"
)

func main() {
	currencies := tables.Currencies()
	rounding := ops.Rounding{Mode: gen.RoundingModeHalfEven, Places: 2}
	day := ops.Day(tables.Today)
	measure.Run(func(c map[string]any) {
		if v, ok := c["value"].(string); ok {
			rounding.Round(v)
			return
		}
		currencies.Round(day, gen.RoundingModeHalfUp, gen.Amount{Amount: gen.Decimal(measure.Field(c, "amount")), Currency: "EUR"})
		ops.Allocate(ops.AllocateOptions{Method: gen.AllocateRequestMethodInOrder, Places: 2},
			gen.Allocation{Total: gen.Decimal(measure.Field(c, "total")), Weights: []gen.Decimal{"1", "2"}})
	}, "round-numbers.json", "allocate-amounts.json", "round-amounts.json")
}
