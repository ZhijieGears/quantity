package data

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/ZhijieGears/gearkit/go/datapack"
	"github.com/ZhijieGears/gearkit/go/datapack/build"

	"github.com/ZhijieGears/quantity/ops"
)

// spelloutPackage is one package under 8 MB, read where it is mapped (launchpad docs/platform/gears.md section 3.3):
// the rule files, plural rules and number symbols of every locale, with the likely subtags and parent locales that
// resolve a tag, each row found by its key (SpelloutKey).
var spelloutPackage = build.Recipe{
	License:     "Unicode-3.0",
	Attribution: cldrAttribution,
	Snapshot:    true,
	Updates:     cldrUpdates,
	Sources: func(time.Time) map[string]string {
		base := "https://registry.npmjs.org/"
		return map[string]string{
			"cldr-rbnf.tgz":         base + "cldr-rbnf/-/cldr-rbnf-" + cldrJSONVersion + ".tgz",
			"cldr-core.tgz":         base + "cldr-core/-/cldr-core-" + cldrJSONVersion + ".tgz",
			"cldr-numbers-full.tgz": base + "cldr-numbers-full/-/cldr-numbers-full-" + cldrJSONVersion + ".tgz",
		}
	},
	Build: func(sources *os.Root, _ []datapack.Source) (datapack.Meta, []datapack.Row, error) {
		rows, err := buildSpellout(sources)
		if err != nil {
			return datapack.Meta{}, nil, err
		}
		for _, r := range rows {
			r.Values["key"] = ops.SpelloutKey(r.Values["kind"], r.Values["locale"], r.Values["name"])
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Values["key"] < rows[j].Values["key"] })
		return datapack.Meta{Columns: spelloutColumns, Keys: map[string][]string{"key": {"key"}}}, rows, nil
	},
}

var spelloutColumns = []string{"key", "kind", "locale", "name", "text"}

func tgzFiles(sources *os.Root, file string, want func(string) bool) (map[string][]byte, error) {
	f, err := sources.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	out := map[string][]byte{}
	t := tar.NewReader(z)
	for {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if want(h.Name) {
			if out[h.Name], err = io.ReadAll(io.LimitReader(t, 1<<26)); err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
		}
	}
}

func cldrLocale(id string) string {
	id = strings.ReplaceAll(id, "_", "-")
	if id == "und" {
		return "root"
	}
	return id
}

var rbnfFiles = map[string]string{"SpelloutRules": "spellout", "OrdinalRules": "ordinal", "NumberingSystemRules": "numbering"}

var pluralOrder = map[string]int{"zero": 0, "one": 1, "two": 2, "few": 3, "many": 4, "other": 5}

func buildSpellout(sources *os.Root) ([]datapack.Row, error) {
	fail := func(err error) ([]datapack.Row, error) { return nil, err }
	var rows []datapack.Row
	add := func(kind, locale, name, text string) {
		rows = append(rows, datapack.Row{From: datapack.OpenFrom, To: datapack.OpenTo, Values: map[string]string{
			"kind": kind, "locale": locale, "name": name, "text": text,
		}})
	}
	rbnf, err := tgzFiles(sources, "cldr-rbnf.tgz", func(n string) bool {
		return path.Dir(n) == "package/rbnf" && path.Ext(n) == ".txt"
	})
	if err != nil {
		return fail(err)
	}
	locales := map[string]bool{}
	for n, b := range rbnf {
		base := strings.TrimSuffix(path.Base(n), ".txt")
		i := strings.LastIndexByte(base, '-')
		name, ok := rbnfFiles[base[i+1:]]
		if i < 0 || !ok {
			return fail(fmt.Errorf("cldr-rbnf: unknown rule file %s", n))
		}
		locale := cldrLocale(base[:i])
		locales[locale] = true
		add("rules", locale, name, string(b))
	}
	core, err := tgzFiles(sources, "cldr-core.tgz", func(n string) bool { return path.Dir(n) == "package/supplemental" })
	if err != nil {
		return fail(err)
	}
	var supplemental struct {
		Supplemental struct {
			Cardinal      map[string]map[string]string `json:"plurals-type-cardinal"`
			Ordinal       map[string]map[string]string `json:"plurals-type-ordinal"`
			ParentLocales struct {
				ParentLocale map[string]string `json:"parentLocale"`
			} `json:"parentLocales"`
			LikelySubtags    map[string]string `json:"likelySubtags"`
			NumberingSystems map[string]struct {
				Digits string `json:"_digits"`
			} `json:"numberingSystems"`
		} `json:"supplemental"`
	}
	for _, f := range []string{"plurals.json", "ordinals.json", "parentLocales.json", "likelySubtags.json", "numberingSystems.json"} {
		b, ok := core["package/supplemental/"+f]
		if !ok {
			return fail(fmt.Errorf("cldr-core has no supplemental/%s", f))
		}
		if err := json.Unmarshal(b, &supplemental); err != nil {
			return fail(fmt.Errorf("%s: %w", f, err))
		}
	}
	sup := supplemental.Supplemental
	for kind, all := range map[string]map[string]map[string]string{"cardinal": sup.Cardinal, "ordinal": sup.Ordinal} {
		for locale, rules := range all {
			var lines []string
			for key, rule := range rules {
				cond, _, _ := strings.Cut(rule, "@")
				lines = append(lines, strings.TrimPrefix(key, "pluralRule-count-")+": "+strings.TrimSpace(cond))
			}
			sort.Slice(lines, func(i, j int) bool {
				ki, _, _ := strings.Cut(lines[i], ":")
				kj, _, _ := strings.Cut(lines[j], ":")
				return pluralOrder[ki] < pluralOrder[kj]
			})
			add("plural", cldrLocale(locale), kind, strings.Join(lines, "\n"))
		}
	}
	for child, parent := range sup.ParentLocales.ParentLocale {
		add("parent", cldrLocale(child), cldrLocale(parent), "")
	}
	numbers, err := tgzFiles(sources, "cldr-numbers-full.tgz", func(n string) bool { return path.Base(n) == "numbers.json" })
	if err != nil {
		return fail(err)
	}
	scripted := map[string]bool{}
	for n, b := range numbers {
		locale := path.Base(path.Dir(n))
		var f struct {
			Main map[string]struct {
				Numbers map[string]json.RawMessage `json:"numbers"`
			} `json:"main"`
		}
		if err := json.Unmarshal(b, &f); err != nil {
			return fail(fmt.Errorf("%s: %w", n, err))
		}
		nums := f.Main[locale].Numbers
		var ns string
		var sym struct{ Decimal, Group, MinusSign string }
		if err := json.Unmarshal(nums["defaultNumberingSystem"], &ns); err != nil {
			return fail(fmt.Errorf("%s: defaultNumberingSystem: %w", n, err))
		}
		if err := json.Unmarshal(nums["symbols-numberSystem-"+ns], &sym); err != nil {
			return fail(fmt.Errorf("%s: symbols of %s: %w", n, ns, err))
		}
		digits := sup.NumberingSystems[ns].Digits
		if digits == "" {
			return fail(fmt.Errorf("%s: numbering system %s has no digits", n, ns))
		}
		add("symbols", cldrLocale(locale), ns, sym.Decimal+"\n"+sym.Group+"\n"+sym.MinusSign+"\n"+digits)
		locales[cldrLocale(locale)] = true
	}
	for l := range locales {
		if parts := strings.Split(l, "-"); len(parts) > 1 && len(parts[1]) == 4 {
			scripted[parts[0]] = true
		}
	}
	for tag, max := range sup.LikelySubtags {
		parts := strings.Split(tag, "-")
		if !scripted[parts[0]] || len(parts) > 2 || len(parts) == 2 && len(parts[1]) == 4 {
			continue
		}
		mparts := strings.Split(max, "-")
		if len(mparts) < 2 {
			return fail(fmt.Errorf("likely subtags of %s: %s has no script", tag, max))
		}
		add("likely", tag, mparts[1], "")
	}
	check := map[string]func(string) error{"rules": ops.ParseRules, "plural": ops.ParsePlurals, "symbols": ops.ParseSymbols}
	for _, r := range rows {
		if f := check[r.Values["kind"]]; f != nil {
			if err := f(r.Values["text"]); err != nil {
				return fail(fmt.Errorf("%s %s %s: %w", r.Values["kind"], r.Values["locale"], r.Values["name"], err))
			}
		}
	}
	return rows, nil
}
