package main

import (
	"github.com/shopspring/decimal"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
)

func main() {
	measure.Run(func(c map[string]any) {
		if d, err := decimal.NewFromString(measure.Str(c["value"])); err == nil {
			_ = d.RoundBank(2).StringFixed(2)
		}
	}, "round-numbers.json")
}
