package data

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ZhijieGears/gearkit/go/datapack"
	"github.com/ZhijieGears/gearkit/go/datapack/build"

	"github.com/ZhijieGears/quantity/ops"
)

// spelloutPackage is split by language (launchpad docs/platform/gears.md section 3.3): spellout-lang-<language>
// holds the rule files, plural rules and number symbols of the locales of one language, with the likely subtags and
// parent locales that resolve its tags, and the rows of the locales of other languages its locales fall back to
// (CLDR 48.0.0 parentLocales: nb and nn to no, hi-Latn to en-IN); spellout-common holds root, where every locale
// ends (UTS #35 part 1 section 4.1).
var spelloutPackage = build.Recipe{
	Snapshot: true,
	Sources: func(time.Time) map[string]string {
		base := "https://registry.npmjs.org/"
		return map[string]string{
			"cldr-rbnf.tgz":         base + "cldr-rbnf/-/cldr-rbnf-" + cldrJSONVersion + ".tgz",
			"cldr-core.tgz":         base + "cldr-core/-/cldr-core-" + cldrJSONVersion + ".tgz",
			"cldr-numbers-full.tgz": base + "cldr-numbers-full/-/cldr-numbers-full-" + cldrJSONVersion + ".tgz",
		}
	},
	Units: spelloutUnits(),
	Unit: func(unit string) build.Package {
		return build.Package{License: "Unicode-3.0", Attribution: cldrAttribution, Build: func(sources *os.Root, recorded []datapack.Source) (datapack.Meta, []datapack.Row, error) {
			split, err := spelloutRows(sources, recorded)
			if err != nil {
				return datapack.Meta{}, nil, err
			}
			return datapack.Meta{Columns: spelloutColumns}, split[unit], nil
		}}
	},
}

func spelloutUnits() []string {
	out := []string{datapack.CommonUnit}
	for _, l := range spelloutLanguages {
		out = append(out, datapack.LangUnit+l)
	}
	return out
}

// spelloutRows reads the cldr-json 48.0.0 archives once for all the units of a build.
var spelloutRows = func() func(*os.Root, []datapack.Source) (map[string][]datapack.Row, error) {
	var mu sync.Mutex
	built := map[string]map[string][]datapack.Row{}
	return func(sources *os.Root, recorded []datapack.Source) (map[string][]datapack.Row, error) {
		mu.Lock()
		defer mu.Unlock()
		key := sources.Name()
		for _, r := range recorded {
			key += " " + r.SHA256
		}
		if s, ok := built[key]; ok {
			return s, nil
		}
		rows, err := buildSpellout(sources)
		if err != nil {
			return nil, err
		}
		s, err := splitSpellout(rows)
		if err != nil {
			return nil, err
		}
		built[key] = s
		return s, nil
	}
}()

// splitSpellout puts each row in the unit of its locale's language and copies the rows a unit's locales fall back to
// in other languages, following the parents as ops.Spellout does: parentLocales, else the locale less its last
// subtag, down to root (UTS #35 part 1 section 4.1). Likely subtags go to the language they start with.
func splitSpellout(rows []datapack.Row) (map[string][]datapack.Row, error) {
	language := func(locale string) string { return strings.ToLower(strings.Split(locale, "-")[0]) }
	locales := map[string][]datapack.Row{}
	parents := map[string]datapack.Row{}
	likely := map[string][]datapack.Row{}
	for _, r := range rows {
		switch locale := r.Values["locale"]; r.Values["kind"] {
		case "likely":
			likely[language(locale)] = append(likely[language(locale)], r)
		case "parent":
			parents[locale] = r
		default:
			locales[locale] = append(locales[locale], r)
		}
	}
	parent := func(l string) string {
		if p, ok := parents[l]; ok {
			return p.Values["name"]
		}
		if k := strings.LastIndexByte(l, '-'); k >= 0 {
			return l[:k]
		}
		return "root"
	}
	byLanguage := map[string]map[string]bool{}
	add := func(lang, locale string) {
		if byLanguage[lang] == nil {
			byLanguage[lang] = map[string]bool{}
		}
		byLanguage[lang][locale] = true
	}
	for l := range locales {
		if l != "root" {
			add(language(l), l)
		}
	}
	for l := range parents {
		add(language(l), l)
	}
	sortSpellout(locales["root"])
	out := map[string][]datapack.Row{datapack.CommonUnit: locales["root"]}
	want := map[string]bool{}
	for _, l := range spelloutLanguages {
		want[l] = true
	}
	for lang, starts := range byLanguage {
		if !want[lang] {
			return nil, fmt.Errorf("CLDR %s has language %s, which spelloutLanguages does not list", cldrJSONVersion, lang)
		}
		delete(want, lang)
		reached := map[string]bool{}
		for start := range starts {
			for l := start; l != "root" && !reached[l]; l = parent(l) {
				reached[l] = true
			}
		}
		unit := slices.Clone(likely[lang])
		for _, l := range slices.Sorted(maps.Keys(reached)) {
			unit = append(unit, locales[l]...)
			if p, ok := parents[l]; ok {
				unit = append(unit, p)
			}
		}
		sortSpellout(unit)
		out[datapack.LangUnit+lang] = unit
	}
	if len(want) > 0 {
		return nil, fmt.Errorf("spelloutLanguages lists %v, which CLDR %s has no data for", slices.Sorted(maps.Keys(want)), cldrJSONVersion)
	}
	return out, nil
}

func sortSpellout(rows []datapack.Row) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i].Values, rows[j].Values
		if a["kind"] != b["kind"] {
			return a["kind"] < b["kind"]
		}
		if a["locale"] != b["locale"] {
			return a["locale"] < b["locale"]
		}
		return a["name"] < b["name"]
	})
}

var spelloutColumns = []string{"kind", "locale", "name", "text"}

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
