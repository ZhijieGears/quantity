package main

import (
	"strconv"

	"github.com/divan/num2words"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
)

func main() {
	measure.Run(func(c map[string]any) {
		if n, err := strconv.Atoi(measure.Str(c["value"])); err == nil {
			_ = num2words.Convert(n)
		}
	}, "spell-numbers.json")
}
