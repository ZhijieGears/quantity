package main

import (
	"time"

	"github.com/ZhijieGears/quantity/gen"
	"github.com/ZhijieGears/quantity/ops"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
	"github.com/ZhijieGears/quantity/bench/tables"
)

func main() {
	currencies := tables.Currencies()
	units := tables.Units()
	spellout := tables.Spellout()
	rounding := ops.Rounding{Mode: gen.RoundingModeHalfEven, Places: 2}
	day := ops.Day(tables.Today)
	measure.Run(func(c map[string]any) {
		v := measure.Str(c["value"])
		switch c["operation"] {
		case "writeChineseAmounts":
			ops.WriteChineseAmount(ops.DefaultCapitalPrefix, v)
			return
		case "readChineseAmounts":
			ops.ReadChineseAmount(ops.DefaultCapitalPrefix, v)
			return
		case "writeChineseDates":
			if t, err := time.Parse(time.DateOnly, v); err == nil {
				ops.WriteChineseDate(t)
			}
			return
		case "readChineseDates":
			ops.ReadChineseDate(v)
			return
		case "calculateQuantities":
			units.Calculate(measure.Str(measure.Param(c, "to")), ops.Precision{Mode: gen.RoundingModeHalfEven}, v)
			return
		}
		if locale := measure.Str(measure.Param(c, "locale")); locale != "" {
			_, _ = spellout.Spell(&gen.SpellRequest{Locale: locale, Values: []gen.Decimal{gen.Decimal(measure.Str(c["value"]))}})
			return
		}
		if v, ok := c["value"].(string); ok {
			rounding.Round(v)
			return
		}
		if u := measure.Field(c, "unit"); u != "" {
			units.Convert(measure.Str(measure.Param(c, "to")), ops.Precision{Mode: gen.RoundingModeHalfEven},
				gen.UnitValue{Number: gen.Decimal(measure.Field(c, "number")), Unit: u})
			return
		}
		currencies.Round(day, gen.RoundingModeHalfUp, gen.Amount{Amount: gen.Decimal(measure.Field(c, "amount")), Currency: "EUR"})
		ops.Allocate(ops.AllocateOptions{Method: gen.AllocateRequestMethodInOrder, Places: 2},
			gen.Allocation{Total: gen.Decimal(measure.Field(c, "total")), Weights: []gen.Decimal{"1", "2"}})
	}, "round-numbers.json", "allocate-amounts.json", "round-amounts.json", "convert-units.json", "spell-numbers.json",
		"write-chinese-amounts.json", "read-chinese-amounts.json", "write-chinese-dates.json", "read-chinese-dates.json",
		"calculate-quantities.json")
}
