package main

import (
	"strconv"

	ntw "moul.io/number-to-words"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
)

func main() {
	measure.Run(func(c map[string]any) {
		if n, err := strconv.Atoi(measure.Str(c["value"])); err == nil {
			_ = ntw.IntegerToEnUs(n)
		}
	}, "spell-numbers.json")
}
