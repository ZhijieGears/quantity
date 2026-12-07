package quantity

import (
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/quantity/internal/casejson"
)

// vector is one stored output of a reference (launchpad docs/platform/gears.md section 2.4): its answer for one case's
// input, a number, a text, an error (it rejects the input) or a skip with why (it cannot express the input).
type vector struct {
	Value  any            `json:"value"`
	Params map[string]any `json:"params"`
	Number string         `json:"number"`
	Text   string         `json:"text"`
	Error  string         `json:"error"`
	Skip   string         `json:"skip"`
}

// readVectors reads the stored outputs of a reference after checking the header that names it exactly as
// candidates.yaml does, with its version and runtime, and that it holds one vector per case of the case file, for the
// same input, in the same order (launchpad docs/platform/gears.md section 2.4).
func readVectors(t *testing.T, name, path, cases string) ([]vector, []map[string]any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("tests", "sources", path))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Reference struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Runtime string `json:"runtime"`
		} `json:"reference"`
		Vectors []vector `json:"vectors"`
	}
	if err := casejson.Decode(b, &f); err != nil {
		t.Fatal(err)
	}
	if r := f.Reference; r.Name != name || r.Version == "" || r.Runtime == "" {
		t.Fatalf("%s: the header names %q %q %q, not %s with its version and runtime", path, r.Name, r.Version, r.Runtime, name)
	}
	c := readCases(t, filepath.Join("tests", "cases", cases)).Cases
	if len(f.Vectors) != len(c) {
		t.Fatalf("%s: %d vectors for %d cases", path, len(f.Vectors), len(c))
	}
	for i, v := range f.Vectors {
		params, _ := c[i]["params"].(map[string]any)
		if !reflect.DeepEqual(v.Value, c[i]["value"]) || !subset(v.Params, params) {
			t.Fatalf("%s: vector %d is %v %v, the case %v %v", path, i, v.Value, v.Params, c[i]["value"], c[i]["params"])
		}
		if v.Skip == "" && v.Number == "" && v.Text == "" && v.Error == "" {
			t.Fatalf("%s: vector %d (%v) has no answer and no reason to skip", path, i, v.Value)
		}
	}
	return f.Vectors, c
}

func subset(v, c map[string]any) bool {
	for k, x := range v {
		if !reflect.DeepEqual(x, c[k]) {
			return false
		}
	}
	return true
}

func ask(t *testing.T, s *httptest.Server, path string, params map[string]any, value any) map[string]any {
	t.Helper()
	req := maps.Clone(params)
	if req == nil {
		req = map[string]any{}
	}
	req["values"] = []any{value}
	code, _, body, err := post(s.URL+path, req)
	var got struct{ Results []map[string]any }
	if err == nil && code == http.StatusOK {
		err = casejson.Decode(body, &got)
	}
	if err != nil || code != http.StatusOK || len(got.Results) != 1 {
		t.Fatalf("%s %v %v: status %d %s %v", path, params, value, code, body, err)
	}
	return got.Results[0]
}

// differences lists, per input, why the contract answers differently from a reference; a listed input must still
// differ, and every listed input must be met exactly once (launchpad docs/platform/gears.md section 2.4).
type differences map[string]string

func (d differences) check(t *testing.T, ref string, met map[string]int, key string, agree bool, detail string) {
	t.Helper()
	why, listed := d[key]
	if listed {
		met[key]++
	}
	switch {
	case listed && agree:
		t.Errorf("%s %s: listed as differing (%s) but agrees", ref, key, why)
	case !listed && !agree:
		t.Errorf("%s %s: %s", ref, key, detail)
	}
}

func (d differences) allMetOnce(t *testing.T, ref string, met map[string]int) {
	t.Helper()
	for key := range d {
		if met[key] != 1 {
			t.Errorf("%s: the difference %s is met %d times, not once", ref, key, met[key])
		}
	}
}

func sameNumber(a, b string) bool {
	x, ok1 := new(big.Rat).SetString(a)
	y, ok2 := new(big.Rat).SetString(b)
	return ok1 && ok2 && x.Cmp(y) == 0
}

// icuSpellDifferences: where the contract answers differently from RuleBasedNumberFormat of ICU4J 78.3, keyed by
// locale, rule set and value.
var icuSpellDifferences = differences{
	"ko spellout-numbering -7.75":              "a rule set without a -x rule: ICU takes Math.floor of the integer part (minus eight point seven five), the Gear the integer part toward zero",
	"ko spellout-numbering -0.5":               "a rule set without a -x rule and no integer part to carry the sign: out_of_range, where ICU writes Math.floor's minus one point five",
	"en spellout-cardinal 9223372036854775808": "beyond 2^63 - 1 the contract answers out_of_range; ICU writes digits",
	"en spellout-cardinal 9999999999999999999": "beyond 2^63 - 1 the contract answers out_of_range; ICU writes digits",
	"en spellout-cardinal 1E20":                "beyond 2^63 - 1 the contract answers out_of_range; ICU writes digits",
	"tg  1":                                    "tg has only the root rules, which write digits: the contract answers unsupported_locale, ICU falls back to the JVM's default locale",
}

// icuReadDifferences: where the contract answers differently from the strict parse of ICU4J 78.3, keyed by locale,
// rule set and text.
var icuReadDifferences = differences{
	"tg  one": "tg has only the root rules: the contract answers unsupported_locale, ICU falls back to the JVM's default locale",
}

// TestSpelloutAgainstIcu4j compares spellNumbers and readNumbers with ICU4J 78.3, the reference, case by case
// (bench/reference/Icu4jSpellout.java writes the vectors): the same text, the same number, or both reject the input.
func TestSpelloutAgainstIcu4j(t *testing.T) {
	s := serverWith(t, dataDir(t), gearkit.Config{})
	p := paths(t)
	for _, op := range []struct {
		file, op string
		diff     differences
	}{
		{"spell-numbers.json", "spellNumbers", icuSpellDifferences},
		{"read-numbers.json", "readNumbers", icuReadDifferences},
	} {
		vs, _ := readVectors(t, "ICU4J", filepath.Join("icu4j", op.file), op.file)
		met := map[string]int{}
		for _, v := range vs {
			got := ask(t, s, p[op.op], v.Params, v.Value)
			key := fmt.Sprintf("%v %v %v", v.Params["locale"], strOr(v.Params["rule_set"]), v.Value)
			var agree bool
			switch {
			case v.Error != "":
				agree = got["problem"] != nil
			case v.Text != "":
				agree = got["text"] == v.Text
			default:
				n, _ := got["number"].(string)
				agree = sameNumber(n, v.Number)
			}
			op.diff.check(t, "ICU4J "+op.op, met, key, agree, fmt.Sprintf("own %v, ICU4J %+v", got, v))
		}
		op.diff.allMetOnce(t, "ICU4J "+op.op, met)
	}
}

func strOr(v any) string {
	s, _ := v.(string)
	return s
}

// icuUnitsLacks are the units of the contract that CLDR 48, and so ICU4J 78.3, does not have: the traditional units of
// data/units_traditional.go and a few US and imperial ones. ICU rejects every conversion from them.
var icuUnitsLacks = []string{
	"jin-cn", "chi-cn", "mu-cn", "li-cn", "dan-cn", "zhang-cn", "cun-cn", "qing-cn", "qian-cn",
	"dou-cn", "jin-hk", "liang-hk", "dan-hk", "chi-hk", "cun-hk", "jin-tw", "liang-tw", "ping-tw", "jia-tw", "kan-jp",
	"kin-jp", "pyeong-kr", "hundredweight", "hundredweight-imperial", "ton-imperial", "pound-troy", "pennyweight", "peck",
	"gill-imperial",
}

// icuUnitsDifferences: where the contract answers differently from UnitsConverter of ICU4J 78.3 for another reason,
// keyed by number, unit and target unit.
var icuUnitsDifferences = differences{
	"1 ounce-troy gram":                         "CLDR 48 rounds ounce-troy to 31.10348 g; the Gear corrects it to 31.1034768 g of NIST Handbook 44 (data/units.go)",
	"1 shaku-length meter":                      "CLDR 48 has shaku_to_m = 4/121; the Gear corrects it to 10/33 m of the 度量衡法 (1891) (data/units.go)",
	"1 sun millimeter":                          "the shaku of CLDR 48 (4/121 m), which the Gear corrects to 10/33 m",
	"1 ken meter":                               "the shaku of CLDR 48 (4/121 m), which the Gear corrects to 10/33 m",
	"1 ri-jp kilometer":                         "the shaku of CLDR 48 (4/121 m), which the Gear corrects to 10/33 m",
	"1 bu-jp square-meter":                      "ICU 78.3 answers 16 significant digits; the Gear's 34 of the exact 400/121 agree with them",
	"1 cho square-meter":                        "ICU 78.3 answers 16 significant digits; the Gear's 34 of the exact fraction agree with them",
	"1 koku liter":                              "ICU 78.3 answers 19 significant digits; the Gear's 34 of the exact fraction agree with them",
	"1 to-jp liter":                             "ICU 78.3 answers 19 significant digits; the Gear's 34 of the exact fraction agree with them",
	"1 beaufort meter-per-second":               "the contract answers unsupported_unit for CLDR's scale unit; ICU converts it to 0.95",
	"0 liter-per-100-kilometer mile-per-gallon": "the reciprocal of 0: the contract answers division_by_zero, ICU 0",
}

// icuTolerance is how far ICU's DECIMAL128 arithmetic (34 digits, rounded at every step) may be from the Gear's exact
// value, relative: within it the two agree (1 celsius to fahrenheit is 212.00000000000000000000000000000004 in ICU 78.3).
var icuTolerance, _ = new(big.Rat).SetString("1e-33")

// TestUnitsAgainstIcu4j compares convertUnits with ICU4J 78.3, the reference, case by case
// (bench/reference/Icu4jUnits.java writes the vectors): the Gear's unrounded value within icuTolerance of ICU's, or
// both reject the input. The case's places and significant are left out, as ICU's value is unrounded.
func TestUnitsAgainstIcu4j(t *testing.T) {
	s := serverWith(t, dataDir(t), gearkit.Config{})
	path := paths(t)["convertUnits"]
	vs, _ := readVectors(t, "ICU4J", filepath.Join("icu4j", "convert-units.json"), "convert-units.json")
	met, lacks := map[string]int{}, map[string]int{}
	for _, v := range vs {
		value, _ := v.Value.(map[string]any)
		unit, _ := value["unit"].(string)
		got := ask(t, s, path, map[string]any{"to": v.Params["to"]}, value)
		if slices.Contains(icuUnitsLacks, unit) {
			lacks[unit]++
			if v.Error == "" {
				t.Errorf("ICU4J convertUnits %s: listed as a unit ICU lacks, but ICU answers %s", unit, v.Number)
			}
			continue
		}
		var agree bool
		if v.Error != "" {
			agree = got["problem"] != nil
		} else {
			n, _ := got["number"].(string)
			own, ok1 := new(big.Rat).SetString(n)
			ref, ok2 := new(big.Rat).SetString(v.Number)
			if ok1 && ok2 {
				d := new(big.Rat).Abs(new(big.Rat).Sub(own, ref))
				agree = d.Cmp(new(big.Rat).Mul(icuTolerance, new(big.Rat).Abs(ref))) <= 0
			}
		}
		icuUnitsDifferences.check(t, "ICU4J convertUnits", met, fmt.Sprintf("%v %v %v", value["number"], unit, v.Params["to"]),
			agree, fmt.Sprintf("own %v, ICU4J %+v", got, v))
	}
	for _, u := range icuUnitsLacks {
		if lacks[u] == 0 {
			t.Errorf("ICU4J convertUnits: %s is listed as a unit ICU lacks but no case converts from it", u)
		}
	}
	icuUnitsDifferences.allMetOnce(t, "ICU4J convertUnits", met)
}

// bigDecimalDifferences: where the contract answers differently from java.math.BigDecimal of Java 25, keyed by value.
var bigDecimalDifferences = differences{
	"1E1001": "the contract limits exponents (out_of_range); BigDecimal rounds the number",
}

// TestRoundingAgainstBigDecimal compares roundNumbers with java.math.BigDecimal of Java 25, the reference, case by
// case (bench/reference/BigDecimalRound.java writes the vectors): the same text, or both reject the input. The cases
// with half_ceiling, half_floor or an increment, which Java has not, are skipped with why.
func TestRoundingAgainstBigDecimal(t *testing.T) {
	s := serverWith(t, dataDir(t), gearkit.Config{})
	path := paths(t)["roundNumbers"]
	vs, _ := readVectors(t, "java.math.BigDecimal", filepath.Join("java-bigdecimal", "round-numbers.json"), "round-numbers.json")
	met, compared := map[string]int{}, 0
	for _, v := range vs {
		if v.Skip != "" {
			continue
		}
		compared++
		got := ask(t, s, path, v.Params, v.Value)
		agree := got["number"] == v.Number
		if v.Error != "" {
			agree = got["problem"] != nil
		}
		bigDecimalDifferences.check(t, "java.math.BigDecimal", met, fmt.Sprint(v.Value), agree, fmt.Sprintf("own %v, Java %+v", got, v))
	}
	if compared == 0 {
		t.Fatal("no vectors compared")
	}
	bigDecimalDifferences.allMetOnce(t, "java.math.BigDecimal", met)
}
