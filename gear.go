package quantity

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"strings"
	"time"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/quantity/gen"
	"github.com/ZhijieGears/quantity/ops"
)

//go:embed gear.yaml
var Manifest []byte

type Gear struct {
	currencies func() (loaded[*ops.Currencies], error)
	units      func() (loaded[*ops.Units], error)
	spellout   func() (loaded[*ops.Spellout], error)
}

// loaded is what a load unit built from its package, or datapack.ErrMissing when the package is not installed: an
// operation that needs it answers gear.data_missing, the others work (launchpad docs/platform/gears.md section 3.3).
type loaded[T any] struct {
	v       T
	missing error
}

func value[T any](load func() (loaded[T], error)) (T, error) {
	l, err := load()
	if err == nil {
		err = l.missing
	}
	return l.v, err
}

var _ gen.Handler = (*Gear)(nil)

// unit registers the load unit named like a package (launchpad docs/platform/performance.md section 2): it opens the
// package and builds from it.
func unit[T any](units *gearkit.Units, data *datapack.Set, name string, build func(*datapack.Pack) (T, error)) func() (loaded[T], error) {
	return gearkit.Unit(units, name, func() (loaded[T], error) {
		p, err := data.Get(name)
		if errors.Is(err, datapack.ErrMissing) {
			return loaded[T]{missing: err}, nil
		}
		if err != nil {
			return loaded[T]{}, err
		}
		v, err := build(p)
		return loaded[T]{v: v}, err
	})
}

func Open(dataDir string, c gearkit.Config) (http.Handler, error) {
	g, _, err := New(dataDir, c)
	if err != nil {
		return nil, err
	}
	return Handler(g)
}

// New opens the Gear on a data directory; its load units (launchpad docs/platform/performance.md section 2) are the
// data packages and what is read from them (the currency table, the units, the spellout rules of root and of each
// language) and the tables of ops.LoadUnits.
func New(dataDir string, c gearkit.Config) (*Gear, *gearkit.Units, error) {
	units := gearkit.NewUnits(c)
	data, err := units.Data(dataDir, Manifest)
	if err != nil {
		return nil, nil, err
	}
	m, err := datapack.ParseManifest(Manifest)
	if err != nil {
		return nil, nil, err
	}
	langs := map[string]func() (loaded[*ops.SpellPack], error){}
	for _, d := range m.Data {
		if l, ok := strings.CutPrefix(d.Name, datapack.LangPackage("spellout", "")); ok {
			langs[l] = unit(units, data, d.Name, func(p *datapack.Pack) (*ops.SpellPack, error) { return ops.NewSpellPack(p), nil })
		}
	}
	lang := func(l string) (*ops.SpellPack, error) {
		load, ok := langs[l]
		if !ok {
			return nil, nil
		}
		return value(load)
	}
	g := &Gear{
		currencies: unit(units, data, "iso4217", func(p *datapack.Pack) (*ops.Currencies, error) { return ops.NewCurrencies(p), nil }),
		units:      unit(units, data, "units", ops.NewUnits),
		spellout: unit(units, data, datapack.CommonPackage("spellout"), func(p *datapack.Pack) (*ops.Spellout, error) {
			return ops.NewSpellout(ops.NewSpellPack(p), lang), nil
		}),
	}
	for _, u := range ops.LoadUnits() {
		gearkit.Unit(units, u.Name, func() (struct{}, error) {
			u.Load()
			return struct{}{}, nil
		})
	}
	if err := units.Start(); err != nil {
		return nil, nil, err
	}
	return g, units, nil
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
	currencies, err := value(g.currencies)
	if err != nil {
		return nil, err
	}
	d := day(req.Date)
	return &gen.DescribeCurrenciesOK{Results: each(req.Values, func(v string) gen.CurrencyResult { return currencies.Describe(d, v) })}, nil
}

func (g *Gear) RoundAmounts(_ context.Context, req *gen.RoundAmountsRequest) (*gen.RoundAmountsOK, error) {
	currencies, err := value(g.currencies)
	if err != nil {
		return nil, err
	}
	d := day(req.Date)
	return &gen.RoundAmountsOK{Results: each(req.Values, func(a gen.Amount) gen.AmountResult { return currencies.Round(d, req.Mode, a) })}, nil
}

func (g *Gear) ConvertCurrencies(_ context.Context, req *gen.ConvertCurrenciesRequest) (*gen.ConvertCurrenciesOK, error) {
	currencies, err := value(g.currencies)
	if err != nil {
		return nil, err
	}
	d := day(req.Date)
	return &gen.ConvertCurrenciesOK{Results: each(req.Values, func(c gen.Conversion) gen.AmountResult { return currencies.Convert(d, req.Mode, c) })}, nil
}

func precision(places, significant gen.OptInt, mode gen.OptRoundingMode) ops.Precision {
	p := ops.Precision{Significant: significant.Or(0), Mode: mode.Or(gen.RoundingModeHalfEven)}
	if n, ok := places.Get(); ok {
		p.Places = &n
	}
	return p
}

func (g *Gear) ConvertUnits(_ context.Context, req *gen.ConvertUnitsRequest) (*gen.ConvertUnitsOK, error) {
	units, err := value(g.units)
	if err != nil {
		return nil, err
	}
	p := precision(req.Places, req.Significant, req.Mode)
	return &gen.ConvertUnitsOK{Results: each(req.Values, func(v gen.UnitValue) gen.QuantityResult { return units.Convert(req.To, p, v) })}, nil
}

func (g *Gear) CalculateQuantities(_ context.Context, req *gen.CalculateRequest) (*gen.CalculateQuantitiesOK, error) {
	units, err := value(g.units)
	if err != nil {
		return nil, err
	}
	p := precision(req.Places, req.Significant, req.Mode)
	to := req.To.Or("")
	return &gen.CalculateQuantitiesOK{Results: each(req.Values, func(v string) gen.QuantityResult { return units.Calculate(to, p, v) })}, nil
}

func (g *Gear) SpellNumbers(_ context.Context, req *gen.SpellRequest) (*gen.SpellNumbersOK, error) {
	spellout, err := value(g.spellout)
	if err != nil {
		return nil, err
	}
	r, err := spellout.Spell(req)
	if err != nil {
		return nil, err
	}
	return &gen.SpellNumbersOK{Results: r}, nil
}

func (g *Gear) ReadNumbers(_ context.Context, req *gen.ReadRequest) (*gen.ReadNumbersOK, error) {
	spellout, err := value(g.spellout)
	if err != nil {
		return nil, err
	}
	r, err := spellout.Read(req)
	if err != nil {
		return nil, err
	}
	return &gen.ReadNumbersOK{Results: r}, nil
}

func (g *Gear) DescribeSpellout(_ context.Context, req *gen.DescribeSpelloutReq) (*gen.DescribeSpelloutOK, error) {
	spellout, err := value(g.spellout)
	if err != nil {
		return nil, err
	}
	out := make([]gen.SpelloutResult, len(req.Values))
	for i, v := range req.Values {
		r, err := spellout.Describe(v)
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
