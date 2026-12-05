package main

import (
	"github.com/Rhymond/go-money"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
)

func main() {
	measure.Run(func(c map[string]any) {
		_, _ = money.New(10000, "USD").Allocate(1, 2)
	}, "allocate-amounts.json")
}
