package compare

import (
	"math/big"
	"time"

	"github.com/MouXiaoJun/cny"

	"github.com/ZhijieGears/quantity/ops"

	"github.com/ZhijieGears/quantity/bench/tables"
)

func chineseAnswer(c map[string]any) string {
	switch c["operation"] {
	case "readChineseAmounts":
		return answer("number")(c)
	case "readChineseDates":
		return answer("date")(c)
	}
	return answer("text")(c)
}

func prefix(c map[string]any) string { return param(c, "prefix", ops.DefaultCapitalPrefix) }

func ownChinese(c map[string]any) string {
	v := str(c["value"])
	switch c["operation"] {
	case "writeChineseAmounts":
		r := ops.WriteChineseAmount(prefix(c), v)
		if p, ok := r.Problem.Get(); ok {
			return problem(string(p))
		}
		return r.Text.Value
	case "readChineseAmounts":
		return number(ops.ReadChineseAmount(prefix(c), v))
	case "writeChineseDates":
		t, err := time.Parse(time.DateOnly, v)
		if err != nil {
			return problem("not_a_date")
		}
		r := ops.WriteChineseDate(t)
		if p, ok := r.Problem.Get(); ok {
			return problem(string(p))
		}
		return r.Text.Value
	}
	r := ops.ReadChineseDate(v)
	if p, ok := r.Problem.Get(); ok {
		return problem(string(p))
	}
	return r.Date.Value.Format(time.DateOnly)
}

// mouxiaojunChinese writes amounts with MouXiaoJun/cny v1.0.1 from exact cents (cny.ConvertCents); it adds no
// prefix, so the prefix is put in front. It neither reads amounts nor writes or reads dates.
func mouxiaojunChinese(c map[string]any) string {
	if c["operation"] != "writeChineseAmounts" {
		return unsupported
	}
	r, ok := new(big.Rat).SetString(str(c["value"]))
	if !ok {
		return unsupported
	}
	r.Mul(r, big.NewRat(100, 1))
	if !r.IsInt() || !r.Num().IsInt64() {
		return unsupported
	}
	s, err := cny.ConvertCents(r.Num().Int64())
	if err != nil {
		return unsupported
	}
	return prefix(c) + s
}

func ownCalculate(c map[string]any) string {
	r := tables.Units().Calculate(param(c, "to", ""), precisionOf(c), str(c["value"]))
	if p, ok := r.Problem.Get(); ok {
		return problem(string(p))
	}
	return r.Number.Value
}
