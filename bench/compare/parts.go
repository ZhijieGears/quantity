package compare

import (
	"fmt"
	"slices"
	"strings"
)

type Candidate struct {
	Name      string
	Run       func(c map[string]any) string
	Footprint string
}

const Own = "自己写"

type Part struct {
	Name       string
	File       string
	Cases      func(c map[string]any) bool
	Want       func(c map[string]any) string
	Candidates []Candidate
}

func param[T any](c map[string]any, k string, def T) T {
	p, _ := c["params"].(map[string]any)
	if v, ok := p[k].(T); ok {
		return v
	}
	return def
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func field(c map[string]any, k string) string {
	v, _ := c["value"].(map[string]any)
	return str(v[k])
}

const unsupported = "unsupported"

func problem(p string) string { return "problem " + p }

func answer(key string) func(c map[string]any) string {
	return func(c map[string]any) string {
		if p, ok := c["problem"]; ok {
			return problem(str(p))
		}
		if l, ok := c[key].([]any); ok {
			out := make([]string, len(l))
			for i, v := range l {
				out[i] = str(v)
			}
			return strings.Join(out, " ")
		}
		return str(c[key])
	}
}

func all(map[string]any) bool { return true }

func inOrder(c map[string]any) bool { return param(c, "method", "") == "in_order" }

var Parts = []Part{
	{"数值修约", "round-numbers.json", all, answer("number"), []Candidate{
		{Own, ownRound, "own"},
		{"shopspring/decimal", shopspringRound, "shopspring"},
		{"cockroachdb/apd", apdRound, "apd"},
		{"govalues/decimal", govaluesRound, "govalues"},
	}},
	{"单位换算", "convert-units.json", all, answer("number"), []Candidate{
		{Own, ownConvertUnits, "own"},
		{"martinlindhe/unit", martinlindheConvert, "martinlindhe-unit"},
		{"bcicen/go-units", goUnitsConvert, "go-units"},
	}},
	{"数字的读法", "spell-numbers.json", all, answer("text"), []Candidate{
		{Own, ownSpell, "own"},
		{"moul.io/number-to-words", moulSpell, "number-to-words"},
		{"divan/num2words", divanSpell, "num2words"},
	}},
	{"按比例分摊", "allocate-amounts.json", inOrder, answer("shares"), []Candidate{
		{Own, ownAllocate, "own"},
		{"bojanz/currency", bojanzAllocate, "bojanz-currency"},
		{"Rhymond/go-money", goMoneyAllocate, "go-money"},
	}},
	{"按币种的小数位舍入", "round-amounts.json", all, answer("amount"), []Candidate{
		{Own, ownRoundAmount, "own"},
		{"bojanz/currency", bojanzRoundAmount, "bojanz-currency"},
	}},
	{"按汇率换算", "convert-currencies.json", all, answer("amount"), []Candidate{
		{Own, ownConvert, "own"},
		{"bojanz/currency", bojanzConvert, "bojanz-currency"},
	}},
}

func Find(names []string) ([]Part, error) {
	if len(names) == 0 {
		return Parts, nil
	}
	var out []Part
	for _, n := range names {
		i := slices.IndexFunc(Parts, func(p Part) bool { return p.Name == n })
		if i < 0 {
			return nil, fmt.Errorf("no part named %q", n)
		}
		out = append(out, Parts[i])
	}
	return out, nil
}

func BenchPart(name string) string { return strings.ReplaceAll(name, " ", "_") }
