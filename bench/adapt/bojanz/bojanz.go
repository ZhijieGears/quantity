// Package bojanz allocates (allocateAmounts), rounds (roundAmounts) and converts (convertCurrencies) amounts with
// bojanz/currency v1.5.1: it allocates in order only, by integer ratios, and takes the minor units of CLDR.
package bojanz

import (
	"errors"
	"strconv"
	"strings"

	"github.com/bojanz/currency"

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
	a, err := currency.NewAmount(kit.Field(c, "total"), code)
	if err != nil {
		return kit.Problem("not_a_number")
	}
	parts, err := a.Allocate(ws...)
	if err != nil {
		return kit.Problem("negative_weight")
	}
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = kit.PositiveZero(p.Number())
	}
	return strings.Join(out, " ")
}

var modes = map[string]currency.RoundingMode{
	"half_up": currency.RoundHalfUp, "half_down": currency.RoundHalfDown, "up": currency.RoundUp,
	"down": currency.RoundDown, "half_even": currency.RoundHalfEven,
}

func rounded(c map[string]any, a currency.Amount) string {
	m, ok := modes[kit.Param(c, "mode")]
	if !ok {
		return kit.Unsupported
	}
	return kit.PositiveZero(a.RoundTo(currency.DefaultDigits, m).Number())
}

func failed(err error) string {
	var invalid currency.InvalidCurrencyCodeError
	if errors.As(err, &invalid) {
		return kit.Problem("unknown_currency")
	}
	return kit.Problem("not_a_number")
}

func RoundAmount(in any) any {
	c := kit.Case(in)
	a, err := currency.NewAmount(kit.Field(c, "amount"), kit.Field(c, "currency"))
	if err != nil {
		return failed(err)
	}
	return rounded(c, a)
}

func Convert(in any) any {
	c := kit.Case(in)
	a, err := currency.NewAmount(kit.Field(c, "amount"), kit.Field(c, "from"))
	if err != nil {
		return failed(err)
	}
	if a, err = a.Convert(kit.Field(c, "to"), kit.Field(c, "rate")); err != nil {
		return failed(err)
	}
	return rounded(c, a)
}
