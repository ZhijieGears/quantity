package compare

import (
	"errors"
	"math/big"
	"strconv"
	"strings"

	"github.com/Rhymond/go-money"
	"github.com/bojanz/currency"
	"github.com/cockroachdb/apd/v3"
	govalues "github.com/govalues/decimal"
	"github.com/shopspring/decimal"

	"github.com/ZhijieGears/quantity/gen"
)

func positiveZero(s string) string {
	if strings.HasPrefix(s, "-") && strings.Trim(s, "-0.") == "" {
		return s[1:]
	}
	return s
}

type rule struct {
	increment   string
	significant int
	places      int
}

func ruleOf(c map[string]any) rule {
	r := rule{places: int(param(c, "places", 0.0)), significant: int(param(c, "significant", 0.0))}
	r.increment, _ = param[any](c, "increment", nil).(string)
	return r
}

func placesFor(n, digits, exp int) int { return n - digits - exp }

var shopspringModes = map[gen.RoundingMode]func(d decimal.Decimal, places int32) decimal.Decimal{
	gen.RoundingModeHalfUp: decimal.Decimal.Round, gen.RoundingModeHalfEven: decimal.Decimal.RoundBank,
	gen.RoundingModeCeiling: decimal.Decimal.RoundCeil, gen.RoundingModeFloor: decimal.Decimal.RoundFloor,
	gen.RoundingModeUp: decimal.Decimal.RoundUp, gen.RoundingModeDown: decimal.Decimal.RoundDown,
}

func shopspringRound(c map[string]any) string {
	round, ok := shopspringModes[mode(c)]
	if !ok {
		return unsupported
	}
	r := ruleOf(c)
	d, err := decimal.NewFromString(str(c["value"]))
	if err != nil {
		return problem("not_a_number")
	}
	switch {
	case r.increment != "":
		inc, err := decimal.NewFromString(r.increment)
		if err != nil || inc.Sign() <= 0 {
			return problem("not_a_number")
		}
		out := round(d.Div(inc), 0).Mul(inc)
		return positiveZero(out.StringFixed(max(-inc.Exponent(), 0)))
	case r.significant > 0:
		places := int32(placesFor(r.significant, int(d.NumDigits()), int(d.Exponent())))
		if d.IsZero() {
			places = max(-d.Exponent(), 0)
		}
		return positiveZero(round(d, places).StringFixed(max(places, 0)))
	}
	return positiveZero(round(d, int32(r.places)).StringFixed(int32(max(r.places, 0))))
}

var apdModes = map[gen.RoundingMode]apd.Rounder{
	gen.RoundingModeHalfEven: apd.RoundHalfEven, gen.RoundingModeHalfUp: apd.RoundHalfUp,
	gen.RoundingModeHalfDown: apd.RoundHalfDown, gen.RoundingModeUp: apd.RoundUp, gen.RoundingModeDown: apd.RoundDown,
	gen.RoundingModeCeiling: apd.RoundCeiling, gen.RoundingModeFloor: apd.RoundFloor,
}

func apdRound(c map[string]any) string {
	rounder, ok := apdModes[mode(c)]
	if !ok {
		return unsupported
	}
	ctx := apd.BaseContext.WithPrecision(2100)
	ctx.Rounding = rounder
	d, _, err := apd.NewFromString(str(c["value"]))
	if err != nil {
		return problem("not_a_number")
	}
	r := ruleOf(c)
	var out apd.Decimal
	switch {
	case r.increment != "":
		inc, _, err := apd.NewFromString(r.increment)
		if err != nil || inc.Sign() <= 0 {
			return problem("not_a_number")
		}
		var q apd.Decimal
		_, _ = ctx.Quo(&q, d, inc)
		_, _ = ctx.Quantize(&q, &q, 0)
		_, _ = ctx.Mul(&out, &q, inc)
		_, _ = ctx.Quantize(&out, &out, min(inc.Exponent, 0))
	case r.significant > 0:
		sc := ctx.WithPrecision(uint32(r.significant))
		_, _ = sc.Round(&out, d)
	default:
		_, _ = ctx.Quantize(&out, d, int32(-r.places))
	}
	return positiveZero(out.Text('f'))
}

var govaluesModes = map[gen.RoundingMode]func(d govalues.Decimal, scale int) govalues.Decimal{
	gen.RoundingModeHalfEven: govalues.Decimal.Round, gen.RoundingModeCeiling: govalues.Decimal.Ceil,
	gen.RoundingModeFloor: govalues.Decimal.Floor, gen.RoundingModeDown: govalues.Decimal.Trunc,
}

func govaluesRound(c map[string]any) string {
	round, ok := govaluesModes[mode(c)]
	if !ok {
		return unsupported
	}
	r := ruleOf(c)
	d, err := govalues.Parse(str(c["value"]))
	if err != nil {
		return problem("not_a_number")
	}
	switch {
	case r.increment != "":
		inc, err := govalues.Parse(r.increment)
		if err != nil || !inc.IsPos() {
			return problem("not_a_number")
		}
		q, err := d.Quo(inc)
		if err != nil {
			return unsupported
		}
		out, err := round(q, 0).Mul(inc)
		if err != nil {
			return unsupported
		}
		return positiveZero(round(out, inc.Scale()).Pad(inc.Scale()).String())
	case r.significant > 0:
		places := placesFor(r.significant, d.Prec(), -d.Scale())
		if d.IsZero() {
			places = d.Scale()
		}
		if places < 0 {
			return unsupported
		}
		return positiveZero(round(d, places).Pad(places).String())
	}
	if r.places < 0 {
		return unsupported
	}
	return positiveZero(round(d, r.places).Pad(r.places).String())
}

var currencyOf = map[int]string{0: "JPY", 2: "USD", 3: "KWD", 4: "CLF"}

func intWeights(c map[string]any) ([]int, bool) {
	var out []int
	for _, w := range weights(c) {
		n, err := strconv.Atoi(w)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

func bojanzAllocate(c map[string]any) string {
	code, ok := currencyOf[int(param(c, "places", 0.0))]
	ws, intOK := intWeights(c)
	if param(c, "method", "") != "in_order" || !ok || !intOK {
		return unsupported
	}
	a, err := currency.NewAmount(field(c, "total"), code)
	if err != nil {
		return problem("not_a_number")
	}
	parts, err := a.Allocate(ws...)
	if err != nil {
		return problem("negative_weight")
	}
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = positiveZero(p.Number())
	}
	return strings.Join(out, " ")
}

func goMoneyAllocate(c map[string]any) string {
	places := int(param(c, "places", 0.0))
	code, ok := currencyOf[places]
	ws, intOK := intWeights(c)
	if param(c, "method", "") != "in_order" || !ok || !intOK {
		return unsupported
	}
	total, ok := new(big.Rat).SetString(field(c, "total"))
	if !ok {
		return problem("not_a_number")
	}
	units := total.Mul(total, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)))
	if !units.IsInt() || !units.Num().IsInt64() {
		return unsupported
	}
	parts, err := money.New(units.Num().Int64(), code).Allocate(ws...)
	if err != nil {
		return problem("negative_weight")
	}
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = positiveZero(new(big.Rat).SetFrac64(p.Amount(), units.Denom().Int64()*pow10(places)).FloatString(places))
	}
	return strings.Join(out, " ")
}

func pow10(n int) int64 {
	p := int64(1)
	for range n {
		p *= 10
	}
	return p
}

var bojanzModes = map[gen.RoundingMode]currency.RoundingMode{
	gen.RoundingModeHalfUp: currency.RoundHalfUp, gen.RoundingModeHalfDown: currency.RoundHalfDown,
	gen.RoundingModeUp: currency.RoundUp, gen.RoundingModeDown: currency.RoundDown,
	gen.RoundingModeHalfEven: currency.RoundHalfEven,
}

func bojanzRounded(c map[string]any, a currency.Amount) string {
	m, ok := bojanzModes[mode(c)]
	if !ok {
		return unsupported
	}
	return positiveZero(a.RoundTo(currency.DefaultDigits, m).Number())
}

func bojanzError(err error) string {
	var invalid currency.InvalidCurrencyCodeError
	if errors.As(err, &invalid) {
		return problem("unknown_currency")
	}
	return problem("not_a_number")
}

func bojanzRoundAmount(c map[string]any) string {
	a, err := currency.NewAmount(field(c, "amount"), field(c, "currency"))
	if err != nil {
		return bojanzError(err)
	}
	return bojanzRounded(c, a)
}

func bojanzConvert(c map[string]any) string {
	a, err := currency.NewAmount(field(c, "amount"), field(c, "from"))
	if err != nil {
		return bojanzError(err)
	}
	if a, err = a.Convert(field(c, "to"), field(c, "rate")); err != nil {
		return bojanzError(err)
	}
	return bojanzRounded(c, a)
}
