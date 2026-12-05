package main

import (
	"github.com/govalues/decimal"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
)

func main() {
	measure.Run(func(c map[string]any) {
		if d, err := decimal.Parse(measure.Str(c["value"])); err == nil {
			_ = d.Round(2).Pad(2).String()
		}
	}, "round-numbers.json")
}
