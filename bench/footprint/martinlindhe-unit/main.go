package main

import (
	"strconv"

	"github.com/martinlindhe/unit"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
)

func main() {
	measure.Run(func(c map[string]any) {
		if v, err := strconv.ParseFloat(measure.Field(c, "number"), 64); err == nil {
			_ = (unit.Length(v) * unit.Foot).Meters()
		}
	}, "convert-units.json")
}
