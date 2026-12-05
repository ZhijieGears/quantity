package compare

import (
	"fmt"
	"slices"
	"strings"
)

// Candidate is one implementation of a part; Same also measures it and the own implementation on the cases it
// passes, when it passes only some (devkit v0.10.3 README, bench.Candidate Same).
type Candidate struct {
	Name      string
	Run       func(c map[string]any) string
	Footprint string
	Same      bool
}

const Own = "自己写"

type Part struct {
	Name       string
	Files      []string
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
	{"数值修约", []string{"round-numbers.json"}, all, answer("number"), []Candidate{
		{Own, ownRound, "own", false},
		{"shopspring/decimal", shopspringRound, "shopspring", false},
		{"cockroachdb/apd", apdRound, "apd", false},
		{"govalues/decimal", govaluesRound, "govalues", false},
	}},
	{"单位换算", []string{"convert-units.json"}, all, answer("number"), []Candidate{
		{Own, ownConvertUnits, "own", false},
		{"martinlindhe/unit", martinlindheConvert, "martinlindhe-unit", false},
		{"bcicen/go-units", goUnitsConvert, "go-units", false},
	}},
	{"数字的读法", []string{"spell-numbers.json"}, all, answer("text"), []Candidate{
		{Own, ownSpell, "own", false},
		{"moul.io/number-to-words", moulSpell, "number-to-words", false},
		{"divan/num2words", divanSpell, "num2words", false},
	}},
	{"按比例分摊", []string{"allocate-amounts.json"}, inOrder, answer("shares"), []Candidate{
		{Own, ownAllocate, "own", false},
		{"bojanz/currency", bojanzAllocate, "bojanz-currency", false},
		{"Rhymond/go-money", goMoneyAllocate, "go-money", false},
	}},
	{"按币种的小数位舍入", []string{"round-amounts.json"}, all, answer("amount"), []Candidate{
		{Own, ownRoundAmount, "own", false},
		{"bojanz/currency", bojanzRoundAmount, "bojanz-currency", false},
	}},
	{"按汇率换算", []string{"convert-currencies.json"}, all, answer("amount"), []Candidate{
		{Own, ownConvert, "own", false},
		{"bojanz/currency", bojanzConvert, "bojanz-currency", false},
	}},
	{"中文大写金额与票据日期", []string{"write-chinese-amounts.json", "read-chinese-amounts.json", "write-chinese-dates.json", "read-chinese-dates.json"}, all, chineseAnswer, []Candidate{
		{Own, ownChinese, "own", false},
		{"MouXiaoJun/cny", mouxiaojunChinese, "mouxiaojun-cny", true},
	}},
	{"带单位的计算", []string{"calculate-quantities.json"}, all, answer("number"), []Candidate{
		{Own, ownCalculate, "own", false},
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
