// Package gounits converts units (convertUnits) with bcicen/go-units v1.0.5, in float64.
package gounits

import (
	"strconv"

	units "github.com/bcicen/go-units"

	"github.com/ZhijieGears/quantity/bench/kit"
)

func Convert(in any) any {
	c := kit.Case(in)
	v, err := strconv.ParseFloat(kit.Field(c, "number"), 64)
	if err != nil {
		return kit.Problem("not_a_number")
	}
	from, err := units.Find(kit.Field(c, "unit"))
	if err != nil {
		return kit.Problem("unknown_unit")
	}
	to, err := units.Find(kit.Param(c, "to"))
	if err != nil {
		return kit.Problem("unknown_unit")
	}
	r, err := units.ConvertFloat(v, from, to)
	if err != nil {
		return kit.Problem("incompatible_units")
	}
	return kit.FloatAnswer(c, r.Float())
}
