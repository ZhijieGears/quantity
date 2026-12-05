package quantity

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"time"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/quantity/data"
	"github.com/ZhijieGears/quantity/gen"
	"github.com/ZhijieGears/quantity/ops"
)

//go:embed gear.yaml
var Manifest []byte

type Gear struct {
	currencies        *ops.Currencies
	currenciesMissing error
	units             *ops.Units
	unitsMissing      error
	spellout          *ops.Spellout
	spelloutMissing   error
}

var _ gen.Handler = (*Gear)(nil)

func load(s *datapack.Set, name string, missing *error, read func(*datapack.Pack) error) error {
	p, err := s.Get(name)
	switch {
	case errors.Is(err, datapack.ErrMissing):
		*missing = err
		return nil
	case err != nil:
		return err
	}
	return read(p)
}

func New(dataDir string) (*Gear, error) {
	s, err := datapack.Load(dataDir, Manifest)
	if err != nil {
		return nil, err
	}
	g := &Gear{}
	if err := load(s, "iso4217", &g.currenciesMissing, func(p *datapack.Pack) error {
		g.currencies = ops.NewCurrencies(p)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := load(s, "units", &g.unitsMissing, func(p *datapack.Pack) (err error) {
		g.units, err = data.UnitsOf(p)
		return err
	}); err != nil {
		return nil, err
	}
	if err := load(s, "spellout", &g.spelloutMissing, func(p *datapack.Pack) (err error) {
		g.spellout, err = data.SpelloutOf(p)
		return err
	}); err != nil {
		return nil, err
	}
	return g, nil
}

func Open(dataDir string) (http.Handler, error) {
	g, err := New(dataDir)
	if err != nil {
		return nil, err
	}
	return Handler(g)
}

func each[V, R any](values []V, f func(V) R) []R {
	out := make([]R, len(values))
	for i, v := range values {
		out[i] = f(v)
	}
	return out
}

func day(d gen.OptDate) int64 {
	return ops.Day(d.Or(time.Now().UTC()))
}

func (g *Gear) RoundNumbers(_ context.Context, req *gen.RoundRequest) (*gen.RoundNumbersOK, error) {
	r := ops.NewRounding(req)
	return &gen.RoundNumbersOK{Results: each(req.Values, func(v gen.Decimal) gen.NumberResult { return r.Round(string(v)) })}, nil
}

func (g *Gear) AllocateAmounts(_ context.Context, req *gen.AllocateRequest) (*gen.AllocateAmountsOK, error) {
	o := ops.AllocateOptions{Method: req.Method, Places: req.Places, Mode: req.Mode.Or(gen.RoundingModeHalfUp)}
	return &gen.AllocateAmountsOK{Results: each(req.Values, func(a gen.Allocation) gen.AllocateResult { return ops.Allocate(o, a) })}, nil
}

func (g *Gear) DescribeCurrencies(_ context.Context, req *gen.CurrencyRequest) (*gen.DescribeCurrenciesOK, error) {
	if g.currenciesMissing != nil {
		return nil, g.currenciesMissing
	}
	d := day(req.Date)
	return &gen.DescribeCurrenciesOK{Results: each(req.Values, func(v string) gen.CurrencyResult { return g.currencies.Describe(d, v) })}, nil
}

func (g *Gear) RoundAmounts(_ context.Context, req *gen.RoundAmountsRequest) (*gen.RoundAmountsOK, error) {
	if g.currenciesMissing != nil {
		return nil, g.currenciesMissing
	}
	d := day(req.Date)
	return &gen.RoundAmountsOK{Results: each(req.Values, func(a gen.Amount) gen.AmountResult { return g.currencies.Round(d, req.Mode, a) })}, nil
}

func (g *Gear) ConvertCurrencies(_ context.Context, req *gen.ConvertCurrenciesRequest) (*gen.ConvertCurrenciesOK, error) {
	if g.currenciesMissing != nil {
		return nil, g.currenciesMissing
	}
	d := day(req.Date)
	return &gen.ConvertCurrenciesOK{Results: each(req.Values, func(c gen.Conversion) gen.AmountResult { return g.currencies.Convert(d, req.Mode, c) })}, nil
}

func precision(places, significant gen.OptInt, mode gen.OptRoundingMode) ops.Precision {
	p := ops.Precision{Significant: significant.Or(0), Mode: mode.Or(gen.RoundingModeHalfEven)}
	if n, ok := places.Get(); ok {
		p.Places = &n
	}
	return p
}

func (g *Gear) ConvertUnits(_ context.Context, req *gen.ConvertUnitsRequest) (*gen.ConvertUnitsOK, error) {
	if g.unitsMissing != nil {
		return nil, g.unitsMissing
	}
	p := precision(req.Places, req.Significant, req.Mode)
	return &gen.ConvertUnitsOK{Results: each(req.Values, func(v gen.UnitValue) gen.QuantityResult { return g.units.Convert(req.To, p, v) })}, nil
}

func (g *Gear) CalculateQuantities(_ context.Context, req *gen.CalculateRequest) (*gen.CalculateQuantitiesOK, error) {
	if g.unitsMissing != nil {
		return nil, g.unitsMissing
	}
	p := precision(req.Places, req.Significant, req.Mode)
	to := req.To.Or("")
	return &gen.CalculateQuantitiesOK{Results: each(req.Values, func(v string) gen.QuantityResult { return g.units.Calculate(to, p, v) })}, nil
}

func (g *Gear) SpellNumbers(_ context.Context, req *gen.SpellRequest) (*gen.SpellNumbersOK, error) {
	if g.spelloutMissing != nil {
		return nil, g.spelloutMissing
	}
	r, err := g.spellout.Spell(req)
	if err != nil {
		return nil, err
	}
	return &gen.SpellNumbersOK{Results: r}, nil
}

func (g *Gear) ReadNumbers(_ context.Context, req *gen.ReadRequest) (*gen.ReadNumbersOK, error) {
	if g.spelloutMissing != nil {
		return nil, g.spelloutMissing
	}
	r, err := g.spellout.Read(req)
	if err != nil {
		return nil, err
	}
	return &gen.ReadNumbersOK{Results: r}, nil
}

func (g *Gear) DescribeSpellout(_ context.Context, req *gen.DescribeSpelloutReq) (*gen.DescribeSpelloutOK, error) {
	if g.spelloutMissing != nil {
		return nil, g.spelloutMissing
	}
	out := make([]gen.SpelloutResult, len(req.Values))
	for i, v := range req.Values {
		r, err := g.spellout.Describe(v)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return &gen.DescribeSpelloutOK{Results: out}, nil
}

func (g *Gear) WriteChineseAmounts(_ context.Context, req *gen.ChineseAmountsRequest) (*gen.WriteChineseAmountsOK, error) {
	prefix := req.Prefix.Or(ops.DefaultCapitalPrefix)
	return &gen.WriteChineseAmountsOK{Results: each(req.Values, func(v string) gen.TextResult { return ops.WriteChineseAmount(prefix, v) })}, nil
}

func (g *Gear) ReadChineseAmounts(_ context.Context, req *gen.ChineseAmountsRequest) (*gen.ReadChineseAmountsOK, error) {
	prefix := req.Prefix.Or(ops.DefaultCapitalPrefix)
	return &gen.ReadChineseAmountsOK{Results: each(req.Values, func(v string) gen.NumberResult { return ops.ReadChineseAmount(prefix, v) })}, nil
}

func (g *Gear) WriteChineseDates(_ context.Context, req *gen.WriteChineseDatesReq) (*gen.WriteChineseDatesOK, error) {
	return &gen.WriteChineseDatesOK{Results: each(req.Values, ops.WriteChineseDate)}, nil
}

func (g *Gear) ReadChineseDates(_ context.Context, req *gen.ReadChineseDatesReq) (*gen.ReadChineseDatesOK, error) {
	return &gen.ReadChineseDatesOK{Results: each(req.Values, ops.ReadChineseDate)}, nil
}

func (g *Gear) NewError(ctx context.Context, err error) *gen.ProblemStatusCode {
	p := gearkit.ProblemFor(ctx, err)
	return &gen.ProblemStatusCode{StatusCode: p.Status, Response: gen.Problem{
		Type: "about:blank", Status: p.Status, Code: p.Code, Retryable: p.Retryable,
		Detail: gen.NewOptString(p.Detail),
	}}
}

func Handler(g *Gear) (http.Handler, error) {
	return gen.NewServer(g,
		gen.WithErrorHandler(gearkit.ErrorHandler),
		gen.WithNotFound(gearkit.NotFound),
		gen.WithMethodNotAllowed(gearkit.MethodNotAllowed),
	)
}
