package main

import (
	"math/big"

	"github.com/MouXiaoJun/cny"

	"github.com/ZhijieGears/quantity/bench/footprint/measure"
)

func main() {
	measure.Run(func(c map[string]any) {
		r, ok := new(big.Rat).SetString(measure.Str(c["value"]))
		if !ok {
			return
		}
		r.Mul(r, big.NewRat(100, 1))
		if r.IsInt() && r.Num().IsInt64() {
			_, _ = cny.ConvertCents(r.Num().Int64())
		}
	}, "write-chinese-amounts.json")
}
