// Package own runs the Gear's own implementation (ops) on the cases of each part: Prepare turns a case into the
// request of the operation outside the timing, Run answers it in the form of bench/kit (devkit v0.13.4 README).
package own

import (
	"strings"
	"time"

	"github.com/ZhijieGears/quantity/bench/kit"
	"github.com/ZhijieGears/quantity/gen"
	"github.com/ZhijieGears/quantity/ops"
)

func mode(c map[string]any, def gen.RoundingMode) gen.RoundingMode {
	if m := kit.Param(c, "mode"); m != "" {
		return gen.RoundingMode(m)
	}
	return def
}

func day(c map[string]any) int64 {
	t, err := time.Parse(time.DateOnly, kit.Param(c, "date"))
	if err != nil {
		panic(err)
	}
	return ops.Day(t)
}

func precision(c map[string]any) ops.Precision {
	p := ops.Precision{Mode: mode(c, gen.RoundingModeHalfEven)}
	p.Significant, _ = kit.Int(c, "significant")
	if n, ok := kit.Int(c, "places"); ok {
		p.Places = &n
	}
	return p
}

func problem(p gen.OptValueProblem) (string, bool) {
	v, ok := p.Get()
	return kit.Problem(string(v)), ok
}

func number(r gen.NumberResult) string {
	if p, ok := problem(r.Problem); ok {
		return p
	}
	return r.Number.Value
}

func quantityOf(r gen.QuantityResult) string {
	if p, ok := problem(r.Problem); ok {
		return p
	}
	return r.Number.Value
}

func amount(r gen.AmountResult) string {
	if p, ok := problem(r.Problem); ok {
		return p
	}
	return r.Amount.Value
}

func text(r gen.TextResult) string {
	if p, ok := problem(r.Problem); ok {
		return p
	}
	return r.Text.Value
}

type rounding struct {
	r     ops.Rounding
	value string
}

func PrepareRound(c map[string]any) any {
	req := &gen.RoundRequest{Mode: mode(c, "")}
	if n, ok := kit.Int(c, "places"); ok {
		req.Places = gen.NewOptInt(n)
	}
	if n, ok := kit.Int(c, "significant"); ok {
		req.Significant = gen.NewOptInt(n)
	}
	if s, ok := kit.Params(c)["increment"].(string); ok {
		req.Increment = gen.NewOptString(s)
	}
	return rounding{ops.NewRounding(req), kit.Value(c)}
}

func Round(in any) any {
	r, _ := in.(rounding)
	return number(r.r.Round(r.value))
}

type allocation struct {
	o ops.AllocateOptions
	a gen.Allocation
}

func PrepareAllocate(c map[string]any) any {
	places, _ := kit.Int(c, "places")
	a := allocation{o: ops.AllocateOptions{
		Method: gen.AllocateRequestMethod(kit.Param(c, "method")), Places: places, Mode: mode(c, gen.RoundingModeHalfUp),
	}, a: gen.Allocation{Total: gen.Decimal(kit.Field(c, "total"))}}
	for _, w := range kit.Weights(c) {
		a.a.Weights = append(a.a.Weights, gen.Decimal(w))
	}
	return a
}

func Allocate(in any) any {
	a, _ := in.(allocation)
	r := ops.Allocate(a.o, a.a)
	if p, ok := problem(r.Problem); ok {
		return p
	}
	return strings.Join(r.Shares, " ")
}

type amountCase struct {
	day  int64
	mode gen.RoundingMode
	a    gen.Amount
	conv gen.Conversion
}

func PrepareAmount(c map[string]any) any {
	return amountCase{day: day(c), mode: mode(c, ""), a: gen.Amount{
		Amount: gen.Decimal(kit.Field(c, "amount")), Currency: kit.Field(c, "currency"),
	}, conv: gen.Conversion{
		Amount: gen.Decimal(kit.Field(c, "amount")), From: kit.Field(c, "from"), To: kit.Field(c, "to"),
		Rate: gen.Decimal(kit.Field(c, "rate")),
	}}
}

func RoundAmount(in any) any {
	a, _ := in.(amountCase)
	return amount(Currencies().Round(a.day, a.mode, a.a))
}

func ConvertCurrency(in any) any {
	a, _ := in.(amountCase)
	return amount(Currencies().Convert(a.day, a.mode, a.conv))
}

type unitCase struct {
	to string
	p  ops.Precision
	v  gen.UnitValue
	e  string
}

func PrepareUnits(c map[string]any) any {
	return unitCase{to: kit.Param(c, "to"), p: precision(c), e: kit.Value(c), v: gen.UnitValue{
		Number: gen.Decimal(kit.Field(c, "number")), Unit: kit.Field(c, "unit"),
	}}
}

func ConvertUnits(in any) any {
	u, _ := in.(unitCase)
	return quantityOf(Units().Convert(u.to, u.p, u.v))
}

func Calculate(in any) any {
	u, _ := in.(unitCase)
	return quantityOf(Units().Calculate(u.to, u.p, u.e))
}

func PrepareSpell(c map[string]any) any {
	req := &gen.SpellRequest{Locale: kit.Param(c, "locale"), Values: []gen.Decimal{gen.Decimal(kit.Value(c))}}
	if rs := kit.Param(c, "rule_set"); rs != "" {
		req.RuleSet = gen.NewOptString(rs)
	}
	return req
}

func Spell(in any) any {
	req, _ := in.(*gen.SpellRequest)
	r, err := Spellout().Spell(req)
	if err != nil {
		return err.Error()
	}
	return text(r[0])
}

type chinese struct{ op, prefix, value string }

func PrepareChinese(c map[string]any) any {
	p, ok := kit.Params(c)["prefix"].(string)
	if !ok {
		p = ops.DefaultCapitalPrefix
	}
	return chinese{kit.Str(c["operation"]), p, kit.Value(c)}
}

func Chinese(in any) any {
	c, _ := in.(chinese)
	switch c.op {
	case "writeChineseAmounts":
		return text(ops.WriteChineseAmount(c.prefix, c.value))
	case "readChineseAmounts":
		return number(ops.ReadChineseAmount(c.prefix, c.value))
	case "writeChineseDates":
		t, err := time.Parse(time.DateOnly, c.value)
		if err != nil {
			return kit.Problem("not_a_date")
		}
		return text(ops.WriteChineseDate(t))
	}
	r := ops.ReadChineseDate(c.value)
	if p, ok := problem(r.Problem); ok {
		return p
	}
	return r.Date.Value.Format(time.DateOnly)
}
