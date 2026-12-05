package main

import (
	"github.com/bojanz/currency"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
)

func main() {
	measure.Run(func(c map[string]any) {
		if a, err := currency.NewAmount(measure.Field(c, "amount"), measure.Field(c, "currency")); err == nil {
			_ = a.RoundTo(currency.DefaultDigits, currency.RoundHalfUp).Number()
		}
		if a, err := currency.NewAmount(measure.Field(c, "total"), "USD"); err == nil {
			_, _ = a.Allocate(1, 2)
		}
	}, "allocate-amounts.json", "round-amounts.json")
}
