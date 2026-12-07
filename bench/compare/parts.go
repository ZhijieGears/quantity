package compare

import (
	"fmt"
	"slices"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/quantity/bench/adapt/apd"
	"github.com/ZhijieGears/quantity/bench/adapt/bojanz"
	"github.com/ZhijieGears/quantity/bench/adapt/gomoney"
	"github.com/ZhijieGears/quantity/bench/adapt/gounits"
	"github.com/ZhijieGears/quantity/bench/adapt/govalues"
	"github.com/ZhijieGears/quantity/bench/adapt/martinlindhe"
	"github.com/ZhijieGears/quantity/bench/adapt/moul"
	"github.com/ZhijieGears/quantity/bench/adapt/mouxiaojun"
	"github.com/ZhijieGears/quantity/bench/adapt/num2words"
	"github.com/ZhijieGears/quantity/bench/adapt/own"
	"github.com/ZhijieGears/quantity/bench/adapt/shopspring"
	"github.com/ZhijieGears/quantity/bench/cases"
	"github.com/ZhijieGears/quantity/bench/kit"
	"github.com/ZhijieGears/quantity/internal/casejson"
)

const Own = "自己写"

type Candidate struct {
	Name      string
	Footprint string
	Prepare   func(c map[string]any) any
	Run       func(in any) any
}

func (c Candidate) Input(k map[string]any) any {
	if c.Prepare == nil {
		return k
	}
	return c.Prepare(k)
}

type Part struct {
	Name       string
	Input      []string
	Candidates []Candidate
	Check      func(got any, k map[string]any) bool
}

func answer(key string) func(got any, k map[string]any) bool {
	want := kit.Want(key)
	return func(got any, k map[string]any) bool { return got == want(k) }
}

var chineseKey = map[string]string{
	"writeChineseAmounts": "text", "readChineseAmounts": "number", "writeChineseDates": "text", "readChineseDates": "date",
}

func chinese(got any, k map[string]any) bool {
	return answer(chineseKey[kit.Str(k["operation"])])(got, k)
}

// Parts: no part has two candidates that pass all its cases, so every part is decided by fit and nothing is timed
// (launchpad docs/platform/gears.md section 2.3): no candidate has a footprint program.
var Parts = []Part{
	{"数值修约", nil, []Candidate{
		{Name: Own, Prepare: own.PrepareRound, Run: own.Round},
		{Name: "shopspring/decimal", Run: shopspring.Round},
		{Name: "cockroachdb/apd", Run: apd.Round},
		{Name: "govalues/decimal", Run: govalues.Round},
	}, answer("number")},
	{"单位换算", nil, []Candidate{
		{Name: Own, Prepare: own.PrepareUnits, Run: own.ConvertUnits},
		{Name: "martinlindhe/unit", Run: martinlindhe.Convert},
		{Name: "bcicen/go-units", Run: gounits.Convert},
	}, answer("number")},
	{"带单位的计算", nil, []Candidate{
		{Name: Own, Prepare: own.PrepareUnits, Run: own.Calculate},
	}, answer("number")},
	{"数字的读法", nil, []Candidate{
		{Name: Own, Prepare: own.PrepareSpell, Run: own.Spell},
		{Name: "moul.io/number-to-words", Run: moul.Spell},
		{Name: "divan/num2words", Run: num2words.Spell},
	}, answer("text")},
	{"按比例分摊", nil, []Candidate{
		{Name: Own, Prepare: own.PrepareAllocate, Run: own.Allocate},
		{Name: "bojanz/currency", Run: bojanz.Allocate},
		{Name: "Rhymond/go-money", Run: gomoney.Allocate},
	}, answer("shares")},
	{"按币种的小数位舍入", nil, []Candidate{
		{Name: Own, Prepare: own.PrepareAmount, Run: own.RoundAmount},
		{Name: "bojanz/currency", Run: bojanz.RoundAmount},
	}, answer("amount")},
	{"按汇率换算", nil, []Candidate{
		{Name: Own, Prepare: own.PrepareAmount, Run: own.ConvertCurrency},
		{Name: "bojanz/currency", Run: bojanz.Convert},
	}, answer("amount")},
	{"中文大写金额与票据日期", nil, []Candidate{
		{Name: Own, Prepare: own.PrepareChinese, Run: own.Chinese},
		{Name: "MouXiaoJun/cny", Run: mouxiaojun.Write},
	}, chinese},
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

func (p Part) Cases(root string) ([]map[string]any, []string, error) {
	src, err := cases.Of(p.Name)
	if err != nil {
		return nil, nil, err
	}
	return src.Read(p.Name, root)
}

func (p Part) BenchCandidates(cs []map[string]any) []bench.Candidate {
	var out []bench.Candidate
	for i, c := range p.Candidates {
		if c.Footprint == "" {
			continue
		}
		b := bench.Candidate{Index: i, Calls: make([]func(), len(cs))}
		for j, k := range cs {
			in := c.Input(k)
			b.Calls[j] = func() { c.Run(in) }
		}
		out = append(out, b)
	}
	return out
}

func (p Part) Passes(c Candidate, in any, k map[string]any, echo []string) (pass bool) {
	defer func() {
		if recover() != nil {
			pass = false
		}
	}()
	if p.Check != nil {
		return p.Check(c.Run(in), k)
	}
	return casejson.Matches(c.Run(in), k, p.Input, echo)
}
