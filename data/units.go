package data

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/ZhijieGears/gearkit/go/datapack"
	"github.com/ZhijieGears/gearkit/go/datapack/build"

	"github.com/ZhijieGears/quantity/ops"
)

// cldr-json (https://github.com/unicode-org/cldr-json, Unicode License v3) publishes the CLDR supplemental data; the
// npm package cldr-core holds supplemental/units.json: the unit conversions, prefixes and constants of UTS #35
// part 6 section 4.
const cldrJSONVersion = "48.0.0"

var unitsPackage = build.Recipe{
	License: "Unicode-3.0",
	Attribution: "Unicode CLDR " + cldrJSONVersion + " (cldr-json), Copyright Unicode, Inc., licensed under the " +
		"Unicode License v3 (https://www.unicode.org/license.txt)",
	Snapshot: true,
	Sources: func(time.Time) map[string]string {
		return map[string]string{"cldr-core.tgz": "https://registry.npmjs.org/cldr-core/-/cldr-core-" + cldrJSONVersion + ".tgz"}
	},
	Build: buildUnits,
}

// cldrCorrections replaces wrong constants of CLDR 48 units.json. shaku_to_m is 4/121 there (0.033 m, which ICU
// 78.3 also gives for shaku-length); the Japanese Weights and Measures Act of 1891 (度量衡法) set 1 尺 = 10/33 m, so
// 1 間 = 6 尺 = 20/11 m, which agrees with the tsubo of CLDR (1 坪 = 1 間² = 400/121 m²).
var cldrCorrections = map[string]string{"shaku_to_m": "10/33"}

// cldrUnitCorrections replaces wrong factors of units in CLDR 48 units.json. ounce-troy is 0.03110348 kg there, a
// rounding; the troy ounce is 480 grains, 31.1034768 g exactly (NIST Handbook 44 (2024), Appendix C).
var cldrUnitCorrections = map[string]string{"ounce-troy": "0.0311034768"}

// cldrUnitFactors are the factors of cldr-json 48.0.0 the corrections replace.
var cldrUnitFactors = map[string]string{"ounce-troy": "0.03110348"}

var unitColumns = []string{"id", "kind", "base", "factor", "offset", "approximate", "special", "source"}

func tgzFile(sources *os.Root, file, name string) ([]byte, error) {
	f, err := sources.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	t := tar.NewReader(z)
	for {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s has no %s", file, name)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if h.Name == name {
			return io.ReadAll(io.LimitReader(t, 1<<26))
		}
	}
}

type cldrUnits struct {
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

// factorParser reads the factor expressions of CLDR units.json (UTS #35 part 6 section 4.2): a product of numbers
// and constants, and after a "/" the product it is divided by.
type factorParser struct {
	units  *cldrUnits
	values map[string]*big.Rat
	approx map[string]bool
}

func (fp *factorParser) constant(name string) (*big.Rat, bool, error) {
	if v, ok := fp.values[name]; ok {
		return v, fp.approx[name], nil
	}
	c, ok := fp.units.Supplemental.UnitConstants[name]
	if !ok {
		return nil, false, fmt.Errorf("unknown constant %q", name)
	}
	fp.values[name] = nil
	v, approx, err := fp.expression(c.Value)
	if err != nil {
		return nil, false, fmt.Errorf("constant %s: %w", name, err)
	}
	approx = approx || c.Status == "approximate"
	fp.values[name], fp.approx[name] = v, approx
	return v, approx, nil
}

func (fp *factorParser) expression(s string) (*big.Rat, bool, error) {
	out := big.NewRat(1, 1)
	approx := false
	for i, product := range strings.Split(s, "/") {
		for _, term := range strings.Split(product, "*") {
			term = strings.TrimSpace(term)
			v, ok := new(big.Rat).SetString(term)
			if !ok {
				var a bool
				var err error
				if v, a, err = fp.constant(term); err != nil {
					return nil, false, err
				}
				if v == nil {
					return nil, false, fmt.Errorf("constant %s refers to itself", term)
				}
				approx = approx || a
			}
			if i == 0 {
				out.Mul(out, v)
			} else {
				out.Quo(out, v)
			}
		}
	}
	return out, approx, nil
}

func flag(b bool) string {
	if b {
		return "1"
	}
	return ""
}

func buildUnits(sources *os.Root, _ []datapack.Source) (datapack.Meta, []datapack.Row, error) {
	fail := func(err error) (datapack.Meta, []datapack.Row, error) { return datapack.Meta{}, nil, err }
	b, err := tgzFile(sources, "cldr-core.tgz", "package/supplemental/units.json")
	if err != nil {
		return fail(err)
	}
	var u cldrUnits
	if err := json.Unmarshal(b, &u); err != nil {
		return fail(err)
	}
	fp := &factorParser{units: &u, values: map[string]*big.Rat{}, approx: map[string]bool{}}
	for name, v := range cldrCorrections {
		c, ok := u.Supplemental.UnitConstants[name]
		if !ok || c.Value == v {
			return fail(fmt.Errorf("CLDR changed the constant %s: drop its correction", name))
		}
		fp.values[name], _ = new(big.Rat).SetString(v)
	}
	for id := range cldrUnitCorrections {
		if c, ok := u.Supplemental.ConvertUnits[id]; !ok || c.Factor != cldrUnitFactors[id] {
			return fail(fmt.Errorf("CLDR changed the unit %s: drop its correction", id))
		}
	}
	var rows []datapack.Row
	for id, p := range u.Supplemental.UnitPrefixes {
		f := new(big.Rat)
		switch {
		case p.Power10 != "":
			f.SetString("1E" + p.Power10)
		case p.Power2 != "":
			var n int
			if _, err := fmt.Sscan(p.Power2, &n); err != nil {
				return fail(fmt.Errorf("prefix %s: %w", id, err))
			}
			f.SetInt(new(big.Int).Lsh(big.NewInt(1), uint(n)))
		}
		rows = append(rows, datapack.Row{From: datapack.OpenFrom, To: datapack.OpenTo, Values: map[string]string{
			"id": id, "kind": "prefix", "factor": f.RatString(), "source": "CLDR",
		}})
	}
	for id, c := range u.Supplemental.ConvertUnits {
		f, approx := big.NewRat(1, 1), false
		if fixed, ok := cldrUnitCorrections[id]; ok {
			c.Factor = fixed
		}
		if c.Factor != "" {
			if f, approx, err = fp.expression(c.Factor); err != nil {
				return fail(fmt.Errorf("unit %s: %w", id, err))
			}
		}
		offset := ""
		if c.Offset != "" {
			o, a, err := fp.expression(c.Offset)
			if err != nil {
				return fail(fmt.Errorf("unit %s: %w", id, err))
			}
			offset, approx = o.RatString(), approx || a
		}
		rows = append(rows, datapack.Row{From: datapack.OpenFrom, To: datapack.OpenTo, Values: map[string]string{
			"id": id, "kind": "unit", "base": c.BaseUnit, "factor": f.RatString(), "offset": offset,
			"approximate": flag(approx), "special": c.Special, "source": "CLDR",
		}})
	}
	for _, t := range ops.TraditionalUnits {
		if _, ok := u.Supplemental.ConvertUnits[t.ID]; ok {
			return fail(fmt.Errorf("CLDR now has the unit %s: drop it from the traditional units", t.ID))
		}
		rows = append(rows, datapack.Row{From: datapack.OpenFrom, To: datapack.OpenTo, Values: map[string]string{
			"id": t.ID, "kind": "unit", "base": t.Base, "factor": t.Factor, "source": t.Source,
		}})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Values["id"] < rows[j].Values["id"] })
	return datapack.Meta{Columns: unitColumns, Keys: map[string][]string{"id": {"id"}}}, rows, nil
}

func UnitsOf(p *datapack.Pack) (*ops.Units, error) {
	defs := make([]ops.UnitRow, p.Rows())
	for r := range p.Rows() {
		defs[r] = ops.UnitRow{
			ID: p.Value(r, "id"), Prefix: p.Value(r, "kind") == "prefix", Base: p.Value(r, "base"),
			Factor: p.Value(r, "factor"), Offset: p.Value(r, "offset"), Approximate: p.Value(r, "approximate") != "",
			Special: p.Value(r, "special") != "",
		}
	}
	return ops.NewUnits(defs)
}
