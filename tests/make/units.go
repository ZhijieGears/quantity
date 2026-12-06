package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// unitDef is a simple unit: value in base units = factor · value + offset (UTS #35 part 6 section 4).
type unitDef struct {
	base    string
	factor  *big.Rat
	offset  *big.Rat
	approx  bool
	special bool
}

type cldrUnitsJSON struct {
	Supplemental struct {
		UnitPrefixes map[string]struct {
			Power10 string `json:"_power10"`
			Power2  string `json:"_power2"`
		} `json:"unitPrefixes"`
		UnitConstants map[string]struct {
			Value  string `json:"_value"`
			Status string `json:"_status"`
		} `json:"unitConstants"`
		ConvertUnits map[string]struct {
			BaseUnit string `json:"_baseUnit"`
			Factor   string `json:"_factor"`
			Offset   string `json:"_offset"`
			Special  string `json:"_special"`
		} `json:"convertUnits"`
	} `json:"supplemental"`
}

// corrections replace two constants of CLDR 48 that disagree with the law: the Japanese 尺 is 10/33 m (度量衡法,
// 1891; CLDR has 4/121) and the troy ounce 480 grains, 31.1034768 g (NIST Handbook 44 (2024) Appendix C; CLDR has
// 31.10348 g).
var corrections = map[string]string{"shaku_to_m": "10/33"}

var unitCorrections = map[string]string{"ounce-troy": "0.0311034768"}

// traditional are the units CLDR 48 lacks, from their legal definitions: 国务院《关于统一我国计量制度的命令》
// (1959) for 市制 (1 市尺 = 1/3 m, 1 市斤 = 1/2 kg = 10 两, 1 两 = 10 钱, 1 担 = 100 斤, 1 市里 = 1500 尺, 1 丈 = 10
// 尺, 1 寸 = 1/10 尺, 1 亩 = 6000 平方尺, 1 顷 = 100 亩, 1 升 = 1 L, 1 斗 = 10 升); Weights and Measures Ordinance
// (Cap. 68) Schedule 1 for Hong Kong (1 catty = 0.60478982 kg = 16 taels, 1 picul = 100 catties, 1 chek = 0.371475
// m = 10 tsun); Taiwan (1 台斤 = 0.6 kg = 16 两, 1 坪 = 400/121 m², 1 甲 = 2934 坪,
// https://en.wikipedia.org/wiki/Taiwanese_units_of_measurement); Japan (1 坪 = 400/121 m², 1 匁 = 3.75 g, 1 貫 =
// 1000 匁, 1 斤 = 160 匁, https://en.wikipedia.org/wiki/Japanese_units_of_measurement); Korea (1 평 = 400/121 m²,
// https://en.wikipedia.org/wiki/Korean_units_of_measurement); NIST Handbook 44 (2024) Appendix C (1 lb =
// 0.45359237 kg = 7000 grains, the short hundredweight 100 lb, the pennyweight 24 grains, the troy pound 5760
// grains, the peck 1/4 bushel of 2150.42 in³) and the Weights and Measures Act 1985 Schedule 1 (the hundredweight
// 112 lb, the ton 2240 lb, the gill 1/32 gallon of 4.54609 L).
var traditional = map[string][2]string{
	"chi-cn": {"meter", "1/3"}, "cun-cn": {"meter", "1/30"}, "zhang-cn": {"meter", "10/3"}, "li-cn": {"meter", "500"},
	"mu-cn": {"square-meter", "6000/9"}, "qing-cn": {"square-meter", "600000/9"},
	"jin-cn": {"kilogram", "1/2"}, "liang-cn": {"kilogram", "1/20"}, "qian-cn": {"kilogram", "1/200"},
	"dan-cn": {"kilogram", "50"}, "sheng-cn": {"cubic-meter", "1/1000"}, "dou-cn": {"cubic-meter", "1/100"},
	"jin-hk": {"kilogram", "0.60478982"}, "liang-hk": {"kilogram", "0.60478982/16"}, "dan-hk": {"kilogram", "60.478982"},
	"chi-hk": {"meter", "0.371475"}, "cun-hk": {"meter", "0.0371475"},
	"jin-tw": {"kilogram", "0.6"}, "liang-tw": {"kilogram", "0.6/16"}, "ping-tw": {"square-meter", "400/121"},
	"jia-tw":   {"square-meter", "2934*400/121"},
	"tsubo-jp": {"square-meter", "400/121"}, "monme-jp": {"kilogram", "0.00375"}, "kan-jp": {"kilogram", "3.75"},
	"kin-jp": {"kilogram", "0.6"}, "pyeong-kr": {"square-meter", "400/121"},
	"hundredweight": {"kilogram", "100*0.45359237"}, "hundredweight-imperial": {"kilogram", "112*0.45359237"},
	"ton-imperial": {"kilogram", "2240*0.45359237"}, "pennyweight": {"kilogram", "24*0.45359237/7000"},
	"pound-troy": {"kilogram", "5760*0.45359237/7000"},
	"peck":       {"cubic-meter", "2150.42*0.0254*0.0254*0.0254/4"}, "gill-imperial": {"cubic-meter", "0.00454609/32"},
}

type unitTable struct {
	units    map[string]unitDef
	prefixes map[string]*big.Rat
}

// units reads supplemental/units.json from the archived cldr-json 48.0.0 (data/units/sources/cldr-core.tgz), the
// source the units package is built from.
var units = sync.OnceValue(func() unitTable {
	b, err := cldrFile(filepath.Join("data", "units", "sources", "cldr-core.tgz"), "package/supplemental/units.json")
	if err != nil {
		panic(err)
	}
	var j cldrUnitsJSON
	if err := json.Unmarshal(b, &j); err != nil {
		panic(err)
	}
	s := j.Supplemental
	consts := map[string]*big.Rat{}
	approx := map[string]bool{}
	var constant func(name string) (*big.Rat, bool)
	constant = func(name string) (*big.Rat, bool) {
		if r, ok := consts[name]; ok {
			return r, approx[name]
		}
		c, ok := s.UnitConstants[name]
		if !ok {
			return nil, false
		}
		text := c.Value
		if v, ok := corrections[name]; ok {
			text = v
		}
		r, a := expression(text, constant)
		consts[name], approx[name] = r, a || c.Status == "approximate"
		return r, approx[name]
	}
	t := unitTable{units: map[string]unitDef{}, prefixes: map[string]*big.Rat{}}
	for name, p := range s.UnitPrefixes {
		if p.Power10 != "" {
			n, _ := strconv.Atoi(p.Power10)
			t.prefixes[name] = pow10(n)
		} else {
			n, _ := strconv.Atoi(p.Power2)
			t.prefixes[name] = new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), uint(n)))
		}
	}
	for id, c := range s.ConvertUnits {
		d := unitDef{base: c.BaseUnit, factor: big.NewRat(1, 1), special: c.Special != ""}
		text := c.Factor
		if v, ok := unitCorrections[id]; ok {
			text = v
		}
		if text != "" {
			d.factor, d.approx = expression(text, constant)
		}
		if c.Offset != "" {
			d.offset, _ = expression(c.Offset, constant)
		}
		t.units[id] = d
	}
	for id, def := range traditional {
		f, _ := expression(def[1], constant)
		t.units[id] = unitDef{base: def[0], factor: f}
	}
	return t
})

// expression evaluates a CLDR factor (UTS #35 part 6 section 4): a product of terms, optionally divided by a second
// product; a term is a decimal number, a fraction or a constant.
func expression(text string, constant func(string) (*big.Rat, bool)) (*big.Rat, bool) {
	approx := false
	product := func(s string) *big.Rat {
		r := big.NewRat(1, 1)
		for _, t := range strings.Split(s, "*") {
			t = strings.TrimSpace(t)
			v, ok := new(big.Rat).SetString(t)
			if !ok {
				var a bool
				if v, a = constant(t); v == nil {
					panic("CLDR constant " + t)
				}
				approx = approx || a
			}
			r.Mul(r, v)
		}
		return r
	}
	num, den, hasDen := strings.Cut(text, "/")
	r := product(num)
	if hasDen {
		r.Quo(r, product(den))
	}
	return r, approx
}

func cldrFile(archive, name string) ([]byte, error) {
	f, err := os.Open(archive) //nolint:gosec // the archived CLDR sources of this repository, as data/build reads them
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	t := tar.NewReader(z)
	for {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New(archive + " has no " + name)
		}
		if err != nil {
			return nil, err
		}
		if h.Name == name {
			return io.ReadAll(t)
		}
	}
}

type quantity struct {
	v       *big.Rat
	dims    map[string]int
	approx  bool
	offsets bool
}

// compound is a unit identifier read as UTS #35 part 6 section 3 describes: components joined by "-", a "per"
// before the denominator, square-, cubic- and powN- before a unit, SI and binary prefixes, numbers.
type compound struct {
	factor  *big.Rat
	offset  *big.Rat
	dims    map[string]int
	approx  bool
	special bool
}

var baseAtoms = []string{
	"kilogram", "meter", "second", "kelvin", "ampere", "candela", "mole", "revolution", "year",
	"part", "bit", "item", "portion", "pixel", "em", "solar-luminosity", "night",
}

// parseUnit reads a unit identifier into its compound, or gives the problem unknown_unit (UTS #35 part 6 section 3,
// https://www.unicode.org/reports/tr35/tr35-info.html#Unit_Identifiers).
func parseUnit(id string) (compound, string) {
	c := compound{factor: big.NewRat(1, 1), dims: map[string]int{}}
	tokens := strings.Split(id, "-")
	sign := 1
	components := 0
	for i := 0; i < len(tokens); {
		if tokens[i] == "per" {
			if sign < 0 {
				return c, "unknown_unit"
			}
			sign = -1
			i++
			continue
		}
		power := 1
		switch t := tokens[i]; {
		case t == "square":
			power, i = 2, i+1
		case t == "cubic":
			power, i = 3, i+1
		case strings.HasPrefix(t, "pow"):
			n, err := strconv.Atoi(t[3:])
			if err != nil || n < 2 || n > 15 {
				return c, "unknown_unit"
			}
			power, i = n, i+1
		}
		if i >= len(tokens) {
			return c, "unknown_unit"
		}
		if n, ok := new(big.Rat).SetString(tokens[i]); ok && digitsOnly(tokens[i]) {
			mulPow(c.factor, n, sign*power)
			i++
			components++
			continue
		}
		d, factor, next := simpleAt(tokens, i)
		if next < 0 {
			return c, "unknown_unit"
		}
		i = next
		components++
		if d.offset != nil {
			c.offset = d.offset
		}
		c.approx = c.approx || d.approx
		c.special = c.special || d.special
		mulPow(c.factor, factor, sign*power)
		for b, n := range baseDims(d.base) {
			c.dims[b] += sign * power * n
		}
	}
	for b, n := range c.dims {
		if n == 0 {
			delete(c.dims, b)
		}
	}
	if components == 0 {
		return c, "unknown_unit"
	}
	if c.offset != nil && (components > 1 || sign < 0) {
		c.offset = nil
	}
	return c, ""
}

func simpleAt(tokens []string, i int) (unitDef, *big.Rat, int) {
	t := units()
	for j := len(tokens); j > i; j-- {
		s := strings.Join(tokens[i:j], "-")
		if d, ok := t.units[s]; ok {
			return d, d.factor, j
		}
		for p, f := range t.prefixes {
			if d, ok := t.units[strings.TrimPrefix(s, p)]; ok && strings.HasPrefix(s, p) && len(s) > len(p) {
				return d, new(big.Rat).Mul(d.factor, f), j
			}
		}
	}
	return unitDef{}, nil, -1
}

func mulPow(r, f *big.Rat, n int) {
	for range abs(n) {
		if n > 0 {
			r.Mul(r, f)
		} else {
			r.Quo(r, f)
		}
	}
}

func baseDims(base string) map[string]int {
	out := map[string]int{}
	tokens := strings.Split(base, "-")
	sign := 1
	for i := 0; i < len(tokens); i++ {
		power := 1
		switch tokens[i] {
		case "per":
			sign = -1
			continue
		case "square":
			power, i = 2, i+1
		case "cubic":
			power, i = 3, i+1
		}
		matched := false
		for _, a := range baseAtoms {
			n := strings.Count(a, "-") + 1
			if i+n <= len(tokens) && strings.Join(tokens[i:i+n], "-") == a {
				out[a] += sign * power
				i += n - 1
				matched = true
				break
			}
		}
		if !matched {
			panic("CLDR base unit " + base)
		}
	}
	return out
}

func inverse(d map[string]int) map[string]int {
	out := map[string]int{}
	for k, v := range d {
		out[k] = -v
	}
	return out
}

// express writes q in the unit c: the same dimension, or its inverse by the reciprocal (https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml
// paths./units/convert).
func express(q quantity, to compound, p obj) obj {
	if to.special {
		return problem("unsupported_unit")
	}
	var r *big.Rat
	switch {
	case maps.Equal(q.dims, to.dims):
		r = new(big.Rat).Set(q.v)
		if to.offset != nil {
			r.Sub(r, to.offset)
		}
		r.Quo(r, to.factor)
	case maps.Equal(q.dims, inverse(to.dims)) && len(q.dims) > 0 && to.offset == nil && !q.offsets:
		if q.v.Sign() == 0 {
			return problem("division_by_zero")
		}
		r = new(big.Rat).Inv(q.v)
		r.Quo(r, to.factor)
	default:
		return problem("incompatible_units")
	}
	return written(r, q.approx || to.approx, p)
}

// written writes a result at places or significant digits when asked, else exactly when it terminates, else at 34
// significant digits; exact says whether the number written is the exact value of exact factors (https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml
// components.schemas.QuantityResult).
func written(r *big.Rat, approx bool, p obj) obj {
	mode := str(p, "mode")
	if mode == "" {
		mode = "half_even"
	}
	var text string
	var value *big.Rat
	if places, ok := integer(p, "places"); ok {
		q := roundAt(r, places, mode)
		text, value = format(q, places), new(big.Rat).Mul(new(big.Rat).SetInt(q), pow10(-places))
	} else if s, ok := terminating(r); ok && !hasInt(p, "significant") {
		text, value = s, r
	} else {
		n, ok := integer(p, "significant")
		if !ok {
			n = 34
		}
		if r.Sign() == 0 {
			return obj{"number": "0", "exact": !approx}
		}
		q, places := significantDigits(r, n, mode)
		text, value = format(q, places), new(big.Rat).Mul(new(big.Rat).SetInt(q), pow10(-places))
	}
	return obj{"number": text, "exact": !approx && value.Cmp(r) == 0}
}

func hasInt(p obj, k string) bool {
	_, ok := integer(p, k)
	return ok
}

// opConvertUnits: https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./units/convert.
func opConvertUnits(p obj, v any) obj {
	to, prob := parseUnit(str(p, "to"))
	if prob != "" {
		return problem(prob)
	}
	val := asObject(v)
	from, prob := parseUnit(str(val, "unit"))
	if prob != "" {
		return problem(prob)
	}
	x, prob := parseDec(str(val, "number"))
	if prob != "" {
		return problem(prob)
	}
	if from.special {
		return problem("unsupported_unit")
	}
	q := quantity{v: new(big.Rat).Mul(x.r, from.factor), dims: from.dims, approx: from.approx, offsets: from.offset != nil}
	if from.offset != nil {
		q.v.Add(q.v, from.offset)
	}
	return express(q, to, p)
}
