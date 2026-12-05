package compare

import (
	"strings"
	"time"

	"github.com/ZhijieGears/quantity/gen"
	"github.com/ZhijieGears/quantity/ops"

	"github.com/ZhijieGears/quantity/bench/tables"
)

func mode(c map[string]any) gen.RoundingMode { return gen.RoundingMode(param(c, "mode", "")) }

func number(r gen.NumberResult) string {
	if p, ok := r.Problem.Get(); ok {
		return problem(string(p))
	}
	return r.Number.Value
}

func roundRequest(c map[string]any) *gen.RoundRequest {
	req := &gen.RoundRequest{Mode: mode(c)}
	if v, ok := param[any](c, "places", nil).(float64); ok {
		req.Places = gen.NewOptInt(int(v))
	}
	if v, ok := param[any](c, "significant", nil).(float64); ok {
		req.Significant = gen.NewOptInt(int(v))
	}
	if v, ok := param[any](c, "increment", nil).(string); ok {
		req.Increment = gen.NewOptString(v)
	}
	return req
}

func ownRound(c map[string]any) string {
	return number(ops.NewRounding(roundRequest(c)).Round(str(c["value"])))
}

func weights(c map[string]any) []string {
	var out []string
	v, _ := c["value"].(map[string]any)
	ws, _ := v["weights"].([]any)
	for _, w := range ws {
		out = append(out, str(w))
	}
	return out
}

func ownAllocate(c map[string]any) string {
	var ws []gen.Decimal
	for _, w := range weights(c) {
		ws = append(ws, gen.Decimal(w))
	}
	r := ops.Allocate(ops.AllocateOptions{
		Method: gen.AllocateRequestMethod(param(c, "method", "")),
		Places: int(param(c, "places", 0.0)),
		Mode:   gen.RoundingMode(param(c, "mode", string(gen.RoundingModeHalfUp))),
	}, gen.Allocation{Total: gen.Decimal(field(c, "total")), Weights: ws})
	if p, ok := r.Problem.Get(); ok {
		return problem(string(p))
	}
	return strings.Join(r.Shares, " ")
}

func amount(r gen.AmountResult) string {
	if p, ok := r.Problem.Get(); ok {
		return problem(string(p))
	}
	return r.Amount.Value
}

func day(c map[string]any) int64 {
	t, err := time.Parse(time.DateOnly, param(c, "date", ""))
	if err != nil {
		panic(err)
	}
	return ops.Day(t)
}

func ownRoundAmount(c map[string]any) string {
	a := gen.Amount{Amount: gen.Decimal(field(c, "amount")), Currency: field(c, "currency")}
	return amount(tables.Currencies().Round(day(c), mode(c), a))
}

func ownConvert(c map[string]any) string {
	v := gen.Conversion{
		Amount: gen.Decimal(field(c, "amount")), From: field(c, "from"), To: field(c, "to"), Rate: gen.Decimal(field(c, "rate")),
	}
	return amount(tables.Currencies().Convert(day(c), mode(c), v))
}
