// Package gomoney allocates amounts (allocateAmounts) with Rhymond/go-money v1.0.15: in order only, by integer ratios,
// on int64 minor units.
package gomoney

import (
	"math/big"
	"strconv"
	"strings"

	"github.com/Rhymond/go-money"

	"github.com/ZhijieGears/quantity/bench/kit"
)

var codeOf = map[int]string{0: "JPY", 2: "USD", 3: "KWD", 4: "CLF"}

func Allocate(in any) any {
	c := kit.Case(in)
	places, _ := kit.Int(c, "places")
	code, ok := codeOf[places]
	if kit.Param(c, "method") != "in_order" || !ok {
		return kit.Unsupported
	}
	var ws []int
	for _, w := range kit.Weights(c) {
		n, err := strconv.Atoi(w)
		if err != nil {
			return kit.Unsupported
		}
		ws = append(ws, n)
	}
	total, ok := new(big.Rat).SetString(kit.Field(c, "total"))
	if !ok {
		return kit.Problem("not_a_number")
	}
	units := total.Mul(total, new(big.Rat).SetInt64(kit.Pow10(places)))
	if !units.IsInt() || !units.Num().IsInt64() {
		return kit.Unsupported
	}
	parts, err := money.New(units.Num().Int64(), code).Allocate(ws...)
	if err != nil {
		return kit.Problem("negative_weight")
	}
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = kit.PositiveZero(new(big.Rat).SetFrac64(p.Amount(), kit.Pow10(places)).FloatString(places))
	}
	return strings.Join(out, " ")
}
