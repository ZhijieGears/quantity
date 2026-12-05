package main

import (
	"strconv"

	units "github.com/bcicen/go-units"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
)

func main() {
	measure.Run(func(c map[string]any) {
		v, err := strconv.ParseFloat(measure.Field(c, "number"), 64)
		if err != nil {
			return
		}
		from, err := units.Find(measure.Field(c, "unit"))
		if err != nil {
			return
		}
		to, err := units.Find(measure.Str(measure.Param(c, "to")))
		if err != nil {
			return
		}
		_, _ = units.ConvertFloat(v, from, to)
	}, "convert-units.json")
}
