package main

import (
	"math/big"
	"strconv"
	"strings"
)

// packageUnits are the traditional units of the units data package that CLDR lacks (contract quantity 0.2.0,
// convertUnits), each from its legal definition, in the CLDR expression syntax over CLDR's constants.
var packageUnits = []cldrUnit{
	// 市制: 国务院《关于统一我国计量制度的命令》(1959) 附《统一公制计量单位中文名称方案》and the 市制 table kept by 国务院《关于在我国统一实行法定计量单位的命令》(1984): 1 市斤 = 0.5
	// kg = 10 两, 1 两 = 10 钱; 1 担 = 100 市斤; 1 市尺 = 1/3 m, 1 丈 = 10 尺, 1 寸 = 1/10 尺, 1 市里 = 150 丈 = 500 m; 1 市亩 = 60 平方丈
	// = 10000/15 m², 1 顷 = 100 亩; 1 市升 = 1 L, 1 斗 = 10 升.
	{"jin-cn", "kilogram", "1/2", "", false},
	{"liang-cn", "kilogram", "1/20", "", false},
	{"qian-cn", "kilogram", "1/200", "", false},
	{"dan-cn", "kilogram", "50", "", false},
	{"chi-cn", "meter", "1/3", "", false},
	{"cun-cn", "meter", "1/30", "", false},
	{"zhang-cn", "meter", "10/3", "", false},
	{"li-cn", "meter", "500", "", false},
	{"mu-cn", "square-meter", "10000/15", "", false},
	{"qing-cn", "square-meter", "1000000/15", "", false},
	{"sheng-cn", "cubic-meter", "0.001", "", false},
	{"dou-cn", "cubic-meter", "0.01", "", false},
	// Hong Kong: Weights and Measures Ordinance (Cap. 68) schedule 2 (https://www.elegislation.gov.hk/hk/cap68): catty
	// 0.604 789 82 kg, tael = 1/16 catty 37.799 363 75 g, picul = 100 catties 60.478 982 kg, chek 0.371 475 m, tsun =
	// 1/10 chek 0.037 147 5 m.
	{"jin-hk", "kilogram", "0.60478982", "", false},
	{"liang-hk", "kilogram", "0.60478982/16", "", false},
	{"dan-hk", "kilogram", "60.478982", "", false},
	{"chi-hk", "meter", "0.371475", "", false},
	{"cun-hk", "meter", "0.0371475", "", false},
	// Taiwan (https://zh.wikipedia.org/wiki/台制): 台斤 600 g = 16 台兩 (37.5 g); 坪 = 400/121 m² (6 尺 squared, 1 尺 = 10/33
	// m); 甲 = 2934 坪.
	{"jin-tw", "kilogram", "0.6", "", false},
	{"liang-tw", "kilogram", "0.6/16", "", false},
	{"ping-tw", "square-meter", "tsubo_to_m2", "", false},
	{"jia-tw", "square-meter", "tsubo_to_m2*2934", "", false},
	// Japan: 計量単位令 (1951) 別表: 坪 = 400/121 m², 匁 = 3.75 g, 貫 = 1000 匁 = 3.75 kg, 斤 = 160 匁 = 600 g.
	{"tsubo-jp", "square-meter", "tsubo_to_m2", "", false},
	{"monme-jp", "kilogram", "0.00375", "", false},
	{"kan-jp", "kilogram", "3.75", "", false},
	{"kin-jp", "kilogram", "0.6", "", false},
	// Korea (https://ko.wikipedia.org/wiki/평): 평 = 400/121 m² (the 坪 of 6 尺 of 10/33 m).
	{"pyeong-kr", "square-meter", "tsubo_to_m2", "", false},
	// US and imperial: NIST Handbook 44 appendix C (hundredweight 100 lb, pennyweight 24 grains, troy pound 12 troy
	// ounces, peck 1/4 bushel) and the UK Weights and Measures Act 1985 schedule 1 (hundredweight 112 lb, ton 2240 lb,
	// gill 1/4 pint = 1/32 gallon).
	{"hundredweight", "kilogram", "lb_to_kg*100", "", false},
	{"hundredweight-imperial", "kilogram", "lb_to_kg*112", "", false},
	{"ton-imperial", "kilogram", "lb_to_kg*2240", "", false},
	{"pound-troy", "kilogram", "lb_to_kg*5760/7000", "", false},
	{"pennyweight", "kilogram", "lb_to_kg*24/7000", "", false},
	{"peck", "cubic-meter", "2150.42*in3_to_m3/4", "", false},
	{"gill-imperial", "cubic-meter", "gal_imp_to_m3/32", "", false},
}

// unitDef is one simple unit: factor and offset to its base unit, x_base = x * factor + offset
// (https://unicode.org/reports/tr35/tr35-info.html, "Conversion Data"), the dimension of the base unit, and whether a
// factor is approximate in CLDR.
type unitDef struct {
	factor, offset *big.Rat
	dims           map[string]int
	approximate    bool
	special        bool
	prefixable     bool
}

var (
	constants = map[string]cldrConstant{}
	units     = map[string]unitDef{}
	// baseAtoms are the base units the base-unit identifiers of CLDR are made of (unitQuantities, CLDR 48.0).
	baseAtoms = []string{
		"candela", "kilogram", "meter", "second", "ampere", "kelvin", "revolution", "item", "part",
		"bit", "pixel", "em", "year", "night",
	}
	// prefixes of CLDR 48.0 (unitPrefixes in units.xml): SI power10 and binary power2.
	siPrefixes = map[string]int{
		"quecto": -30, "ronto": -27, "yocto": -24, "zepto": -21, "atto": -18, "femto": -15,
		"pico": -12, "nano": -9, "micro": -6, "milli": -3, "centi": -2, "deci": -1, "deka": 1, "hecto": 2, "kilo": 3,
		"mega": 6, "giga": 9, "tera": 12, "peta": 15, "exa": 18, "zetta": 21, "yotta": 24, "ronna": 27, "quetta": 30,
	}
	binaryPrefixes = map[string]int{
		"kibi": 10, "mebi": 20, "gibi": 30, "tebi": 40, "pebi": 50, "exbi": 60,
		"zebi": 70, "yobi": 80,
	}
)

func init() {
	for _, c := range cldrConstants {
		constants[c.name] = c
	}
	atoms := map[string]unitDef{}
	for _, a := range baseAtoms {
		atoms[a] = unitDef{factor: big.NewRat(1, 1), offset: new(big.Rat), dims: map[string]int{a: 1}}
	}
	add := func(list []cldrUnit, prefixable bool) {
		for _, u := range list {
			base, p := parseIdentifier(u.base, atoms)
			if p != "" {
				panic("base unit " + u.base + ": " + p)
			}
			d := unitDef{factor: big.NewRat(1, 1), offset: new(big.Rat), dims: base.dims, special: u.special, prefixable: prefixable}
			if u.factor != "" {
				d.factor, d.approximate = evalExpression(u.factor)
			}
			d.factor.Mul(d.factor, base.factor)
			if u.offset != "" {
				var approx bool
				d.offset, approx = evalExpression(u.offset)
				d.approximate = d.approximate || approx
			}
			units[u.source] = d
		}
	}
	add(cldrUnits, true)
	add(packageUnits, false)
}

// evalExpression evaluates a CLDR 48.0 factor: the terms before the first / multiplied, divided by the product of the
// terms after it; a term is a decimal number or a constant. The bool is whether an approximate constant is used.
func evalExpression(s string) (*big.Rat, bool) {
	num, den, _ := strings.Cut(s, "/")
	r, approx := product(num)
	if den != "" {
		d, a := product(den)
		r.Quo(r, d)
		approx = approx || a
	}
	return r, approx
}

func product(s string) (*big.Rat, bool) {
	r, approx := big.NewRat(1, 1), false
	for _, t := range strings.Split(s, "*") {
		t = strings.TrimSpace(t)
		if d, p := parseDecimal(t); p == "" {
			r.Mul(r, d.value)
			continue
		}
		c, ok := constants[t]
		if !ok {
			panic("unknown constant " + t)
		}
		v, a := evalExpression(c.value)
		r.Mul(r, v)
		approx = approx || a || c.approximate
	}
	return r, approx
}

// unitValue is a parsed CLDR 48.0 unit identifier: its factor to the base units, its dimension, the offset when it is a
// single unit with one (celsius), and its flags.
type unitValue struct {
	factor, offset *big.Rat
	dims           map[string]int
	approximate    bool
	special        bool
}

// parseUnit parses a unit identifier of https://unicode.org/reports/tr35/tr35-info.html ("Unit Identifiers"); the
// problem is unknown_unit or, for a unit CLDR converts by a scale, unsupported_unit.
func parseUnit(id string) (unitValue, string) {
	u, p := parseIdentifier(id, units)
	if p == "" && u.special {
		return u, "unsupported_unit"
	}
	return u, p
}

// parseIdentifier (https://unicode.org/reports/tr35/tr35-info.html): core_unit_identifier = product_unit ("-per-"
// product_unit)* | "per-" product_unit ("-per-" product_unit)*; everything after the first per is in the denominator. A
// product_unit is single units joined by "-", each with an optional dimensionality prefix (square-, cubic-, pow2- to
// pow15-) and an SI or binary prefix, or a number component (100 in liter-per-100-kilometer). The longest known unit
// name is taken first, so fluid-ounce-imperial is one unit.
func parseIdentifier(id string, table map[string]unitDef) (unitValue, string) {
	u := unitValue{factor: big.NewRat(1, 1), offset: new(big.Rat), dims: map[string]int{}}
	var num string
	var dens []string
	if rest, ok := strings.CutPrefix(id, "per-"); ok {
		dens = strings.Split(rest, "-per-")
	} else {
		parts := strings.Split(id, "-per-")
		num, dens = parts[0], parts[1:]
	}
	singles := 0
	var single unitDef
	var singlePower int
	numbers := false
	apply := func(s string, sign int) bool {
		if s == "" {
			return false
		}
		tokens := strings.Split(s, "-")
		for i := 0; i < len(tokens); {
			power := 1
			switch t := tokens[i]; {
			case t == "square":
				power, i = 2, i+1
			case t == "cubic":
				power, i = 3, i+1
			case strings.HasPrefix(t, "pow"):
				n, err := strconv.Atoi(t[3:])
				if err != nil || n < 2 || n > 15 {
					return false
				}
				power, i = n, i+1
			}
			if i >= len(tokens) {
				return false
			}
			if n, err := strconv.ParseUint(tokens[i], 10, 64); err == nil && power == 1 && tokens[i][0] != '0' {
				f := new(big.Rat).SetInt(new(big.Int).SetUint64(n))
				if sign < 0 {
					f.Inv(f)
				}
				u.factor.Mul(u.factor, f)
				numbers = true
				i++
				continue
			}
			var d unitDef
			found := 0
			for j := len(tokens); j > i && found == 0; j-- {
				if def, ok := lookupSimple(strings.Join(tokens[i:j], "-"), table); ok {
					d, found = def, j
				}
			}
			if found == 0 {
				return false
			}
			i = found
			f := new(big.Rat).Set(d.factor)
			for k := 1; k < power; k++ {
				f.Mul(f, d.factor)
			}
			if sign < 0 {
				f.Inv(f)
			}
			u.factor.Mul(u.factor, f)
			for dim, e := range d.dims {
				u.dims[dim] += sign * power * e
			}
			u.approximate = u.approximate || d.approximate
			u.special = u.special || d.special
			singles++
			single, singlePower = d, sign*power
		}
		return true
	}
	if num != "" || len(dens) == 0 {
		if !apply(num, 1) {
			return u, "unknown_unit"
		}
	}
	for _, d := range dens {
		if !apply(d, -1) {
			return u, "unknown_unit"
		}
	}
	for dim, e := range u.dims {
		if e == 0 {
			delete(u.dims, dim)
		}
	}
	// The offset applies only to a unit that is one single unit (celsius); in a compound unit CLDR 48.0 ignores it.
	if singles == 1 && singlePower == 1 && !numbers {
		u.offset = new(big.Rat).Set(single.offset)
		u.approximate = u.approximate || single.approximate
	}
	return u, ""
}

// lookupSimple finds a simple unit (CLDR 48.0): a name of the table, or a CLDR unit with an SI or binary prefix
// (kilometer, gibibyte).
func lookupSimple(name string, table map[string]unitDef) (unitDef, bool) {
	if d, ok := table[name]; ok {
		return d, true
	}
	scale := func(d unitDef, f *big.Rat) unitDef {
		d.factor = new(big.Rat).Mul(d.factor, f)
		return d
	}
	for p, e := range siPrefixes {
		if rest, ok := strings.CutPrefix(name, p); ok {
			if d, ok := table[rest]; ok && d.prefixable {
				return scale(d, pow10(e)), true
			}
		}
	}
	for p, e := range binaryPrefixes {
		if rest, ok := strings.CutPrefix(name, p); ok {
			if d, ok := table[rest]; ok && d.prefixable {
				return scale(d, new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), uint(e)))), true
			}
		}
	}
	return unitDef{}, false
}

func sameDims(a, b map[string]int, sign int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != sign*v {
			return false
		}
	}
	return true
}

// convert writes x, given in base units (with the from unit's offset already applied), in the unit to: the same
// dimension divides by the factor after taking off the offset; the inverse dimension takes the reciprocal
// (liter-per-100-kilometer to mile-per-gallon), where zero is division_by_zero (contract quantity 0.2.0, convertUnits).
func convert(base *big.Rat, dims map[string]int, to unitValue) (*big.Rat, string) {
	switch {
	case sameDims(dims, to.dims, 1):
		r := new(big.Rat).Sub(base, to.offset)
		return r.Quo(r, to.factor), ""
	case len(dims) > 0 && sameDims(dims, to.dims, -1):
		if base.Sign() == 0 {
			return nil, "division_by_zero"
		}
		r := new(big.Rat).Mul(base, to.factor)
		return r.Inv(r), ""
	}
	return nil, "incompatible_units"
}

// opConvertUnits is convertUnits of contract/openapi.yaml (quantity 0.2.0): exact, by the rational factors; exact is
// false when the written number is not the exact value or a factor is approximate in CLDR.
func opConvertUnits(params obj, value any) obj {
	v := asObject(value)
	x, p := parseDecimal(asText(v["number"]))
	if p != "" {
		return problem(p)
	}
	from, p := parseUnit(asText(v["unit"]))
	if p != "" {
		return problem(p)
	}
	to, p := parseUnit(str(params, "to"))
	if p != "" {
		return problem(p)
	}
	base := new(big.Rat).Mul(x.value, from.factor)
	base.Add(base, from.offset)
	r, p := convert(base, from.dims, to)
	if p != "" {
		return problem(p)
	}
	number, exact := roundWritten(r, params)
	return obj{"number": number, "exact": exact && !from.approximate && !to.approximate}
}
