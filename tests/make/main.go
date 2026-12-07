// Command make writes tests/cases/*.json into the directory it is given (go run ./tests/make tests) for the
// operations whose expected results are computed: each case's result comes from this reference implementation of
// contract/openapi.yaml, written from the contract's words and the standards and laws it names, in math/big
// rationals, never calling the Gear's code (launchpad docs/platform/gears.md section 2.4). A case that reproduces a
// published example asserts the published figures under check, so the reference itself is checked against them. The
// case files of spellNumbers, readNumbers and describeSpellout hold ICU4J 78.3's output and are not made here.
package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/ZhijieGears/quantity/internal/casejson"
)

//go:embed inputs/*.json
var inputs embed.FS

type obj = map[string]any

var ops = map[string]func(params obj, value any) obj{
	"roundNumbers":        opRoundNumbers,
	"allocateAmounts":     opAllocate,
	"describeCurrencies":  opDescribeCurrency,
	"roundAmounts":        opRoundAmount,
	"convertCurrencies":   opConvertCurrency,
	"convertUnits":        opConvertUnits,
	"calculateQuantities": opCalculate,
	"writeChineseAmounts": opWriteChineseAmount,
	"readChineseAmounts":  opReadChineseAmount,
	"writeChineseDates":   opWriteChineseDate,
	"readChineseDates":    opReadChineseDate,
}

type input struct {
	Operation string `json:"operation"`
	Note      string `json:"note"`
	Cases     []struct {
		Note   string `json:"note"`
		Source string `json:"source"`
		Params obj    `json:"params"`
		Value  any    `json:"value"`
		Check  obj    `json:"check"`
	} `json:"cases"`
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tests/make <directory>")
		os.Exit(2)
	}
	testsDir = os.Args[1]
	if err := loadCurrencies(testsDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := write(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func write(dir string) (err error) {
	files, err := inputs.ReadDir("inputs")
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() {
		if e := root.Close(); err == nil {
			err = e
		}
	}()
	if err := root.MkdirAll("cases", 0o750); err != nil {
		return err
	}
	for _, f := range files {
		b, err := inputs.ReadFile("inputs/" + f.Name())
		if err != nil {
			return err
		}
		var in input
		if err := casejson.Decode(b, &in); err != nil {
			return fmt.Errorf("%s: %w", f.Name(), err)
		}
		op, ok := ops[in.Operation]
		if !ok {
			return fmt.Errorf("%s: no reference for %s", f.Name(), in.Operation)
		}
		var cases []any
		var results []obj
		var values []any
		for i, c := range in.Cases {
			res := op(c.Params, c.Value)
			results, values = append(results, res), append(values, c.Value)
			if c.Check != nil && !casejson.Matches(res, c.Check, nil, nil) {
				return fmt.Errorf("%s case %d (%s): the reference gives %v, the published result is %v", in.Operation, i, c.Note, res, c.Check)
			}
			if c.Source != "reference" && !strings.HasPrefix(c.Source, "https://") {
				return fmt.Errorf("%s case %d: source %q is neither reference nor an https URL", in.Operation, i, c.Source)
			}
			out := obj{"value": c.Value, "source": c.Source}
			if c.Params != nil {
				out["params"] = c.Params
			}
			for k, v := range res {
				out[k] = v
			}
			if c.Note != "" {
				out["note"] = c.Note
			}
			cases = append(cases, out)
		}
		if in.Operation == "calculateQuantities" {
			if err := checkPint(results, values); err != nil {
				return err
			}
		}
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", " ")
		if err := enc.Encode(obj{"operation": in.Operation, "note": in.Note, "cases": cases}); err != nil {
			return err
		}
		if err := root.WriteFile(path.Join("cases", f.Name()), buf.Bytes(), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func str(m obj, k string) string { s, _ := m[k].(string); return s }

func integer(m obj, k string) (int, bool) {
	n, ok := m[k].(json.Number)
	if !ok {
		return 0, false
	}
	i, err := n.Int64()
	return int(i), err == nil
}

func problem(p string) obj { return obj{"problem": p} }

func asText(v any) string {
	s, ok := v.(string)
	if !ok {
		panic(fmt.Sprintf("want a string, the input has %v", v))
	}
	return s
}

func asObject(v any) obj {
	o, ok := v.(obj)
	if !ok {
		panic(fmt.Sprintf("want an object, the input has %v", v))
	}
	return o
}

func asList(v any) []any {
	l, ok := v.([]any)
	if !ok {
		panic(fmt.Sprintf("want a list, the input has %v", v))
	}
	return l
}
