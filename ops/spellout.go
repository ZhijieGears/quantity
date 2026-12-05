package ops

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/quantity/gen"
)

var ruleFileNames = []string{"spellout", "ordinal", "numbering"}

// SpellPack is one package of the spellout table (data.spelloutPackage): spellout-common, or the
// spellout-lang-<language> of one language with the locales it falls back to.
type SpellPack struct {
	p       *datapack.Pack
	rules   map[string]int
	plurals map[string][2]int
	symbols map[string]int
	parents map[string]string
	scripts map[string]string
}

func NewSpellPack(p *datapack.Pack) *SpellPack {
	s := &SpellPack{
		p: p, rules: map[string]int{}, plurals: map[string][2]int{}, symbols: map[string]int{},
		parents: map[string]string{}, scripts: map[string]string{},
	}
	for r := range p.Rows() {
		locale, name := p.Value(r, "locale"), p.Value(r, "name")
		switch p.Value(r, "kind") {
		case "rules":
			s.rules[locale+"/"+name] = r
		case "plural":
			rows := s.plurals[locale]
			if name == "ordinal" {
				rows[1] = r + 1
			} else {
				rows[0] = r + 1
			}
			s.plurals[locale] = rows
		case "symbols":
			s.symbols[locale] = r
		case "parent":
			s.parents[locale] = name
		case "likely":
			s.scripts[locale] = name
		}
	}
	return s
}

// Spellout reads a tag's locales from the package of its language, given by lang (nil without a package for that
// language, datapack.ErrMissing when it is not installed), and root from common (launchpad docs/platform/gears.md
// section 3.3).
type Spellout struct {
	common *SpellPack
	lang   func(language string) (*SpellPack, error)

	mu           sync.Mutex
	files        map[string]*ruleFile
	pluralRules  map[string]*pluralRules
	numberSymbol map[string]*numberSymbols
	locales      map[string]spellLocale
}

const localeCacheSize = 4096

func NewSpellout(common *SpellPack, lang func(language string) (*SpellPack, error)) *Spellout {
	return &Spellout{
		common: common, lang: lang, files: map[string]*ruleFile{}, pluralRules: map[string]*pluralRules{},
		numberSymbol: map[string]*numberSymbols{}, locales: map[string]spellLocale{},
	}
}

func ParsePlurals(text string) error {
	_, err := parsePluralRules(text)
	return err
}

func ParseRules(text string) error {
	_, err := parseRuleFile(text)
	return err
}

func parseSymbols(text string) (*numberSymbols, error) {
	f := strings.SplitN(text, "\n", 4)
	if len(f) != 4 {
		return nil, fmt.Errorf("number symbols %q", text)
	}
	return newNumberSymbols(f[0], f[1], f[2], f[3]), nil
}

func ParseSymbols(text string) error {
	_, err := parseSymbols(text)
	return err
}

func (s *Spellout) symbolsOf(p *SpellPack, locale string) (*numberSymbols, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sym, ok := s.numberSymbol[locale]; ok {
		return sym, nil
	}
	sym, err := parseSymbols(p.p.Value(p.symbols[locale], "text"))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", locale, err)
	}
	s.numberSymbol[locale] = sym
	return sym, nil
}

func (s *Spellout) pluralsOf(pack *SpellPack, locale string) (*pluralRules, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.pluralRules[locale]; ok {
		return p, nil
	}
	p := &pluralRules{}
	for i, row := range pack.plurals[locale] {
		if row == 0 {
			continue
		}
		rules, err := parsePluralRules(pack.p.Value(row-1, "text"))
		if err != nil {
			return nil, fmt.Errorf("plural rules of %s: %w", locale, err)
		}
		if i == 1 {
			p.ordinal = rules
		} else {
			p.cardinal = rules
		}
	}
	s.pluralRules[locale] = p
	return p, nil
}

func isAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i] | 0x20; c < 'a' || c > 'z' {
			return false
		}
	}
	return s != ""
}

// language is the language subtag of a BCP 47 tag (RFC 5646 section 2.2.1), lower case, or "" when the tag does not
// start with one.
func language(tag string) string {
	l, _, _ := strings.Cut(strings.ReplaceAll(tag, "_", "-"), "-")
	if !isAlpha(l) || len(l) < 2 || len(l) > 8 {
		return ""
	}
	return strings.ToLower(l)
}

// chain gives the locales to look in for a BCP 47 tag, most specific first, ending with root: the script is added
// from the likely subtags when it is not the language's default (zh-TW is zh-Hant-TW), then the parent locales of
// CLDR, else the tag without its last subtag (UTS #35 part 1 section 4.1). The likely subtags and parents are in the
// package of the tag's language (nil without one).
func chain(tag string, p *SpellPack) []string {
	parts := strings.FieldsFunc(tag, func(r rune) bool { return r == '-' || r == '_' })
	lang := language(tag)
	if lang == "" || len(parts) == 0 {
		return nil
	}
	var scripts, parents map[string]string
	if p != nil {
		scripts, parents = p.scripts, p.parents
	}
	script, region := "", ""
	rest := parts[1:]
	if len(rest) > 0 && len(rest[0]) == 4 && isAlpha(rest[0]) {
		script = strings.ToUpper(rest[0][:1]) + strings.ToLower(rest[0][1:])
		rest = rest[1:]
	}
	if len(rest) > 0 && (len(rest[0]) == 2 && isAlpha(rest[0]) || len(rest[0]) == 3 && strings.Trim(rest[0], "0123456789") == "") {
		region = strings.ToUpper(rest[0])
	}
	if script == "" && region != "" {
		script = scripts[lang+"-"+region]
	}
	if script == scripts[lang] {
		script = ""
	}
	id := lang
	for _, p := range []string{script, region} {
		if p != "" {
			id += "-" + p
		}
	}
	var out []string
	for id != "" && len(out) < 8 {
		out = append(out, id)
		switch p, ok := parents[id]; {
		case ok:
			id = p
		case strings.Contains(id, "-"):
			id = id[:strings.LastIndexByte(id, '-')]
		case id != "root":
			id = "root"
		default:
			id = ""
		}
	}
	return out
}

type located struct {
	locale string
	p      *SpellPack
}

// locate pairs each locale of the chain with its package: root with common, the others with the package of the
// tag's language (launchpad docs/platform/gears.md section 3.3).
func (s *Spellout) locate(chain []string, lang *SpellPack) []located {
	out := make([]located, 0, len(chain))
	for _, l := range chain {
		switch {
		case l == "root":
			out = append(out, located{l, s.common})
		case lang != nil:
			out = append(out, located{l, lang})
		}
	}
	return out
}

func (s *Spellout) compiled(k ruleKey) (*ruleFile, error) {
	key := k.key
	s.mu.Lock()
	defer s.mu.Unlock()
	if f, ok := s.files[key]; ok {
		return f, nil
	}
	f, err := parseRuleFile(k.p.p.Value(k.p.rules[key], "text"))
	if err != nil {
		return nil, fmt.Errorf("rules %s: %w", key, err)
	}
	s.files[key] = f
	return f, nil
}

type ruleKey struct {
	key string
	p   *SpellPack
}

type spellLocale struct {
	env  *env
	data string
	keys []ruleKey
}

func (s *Spellout) locale(tag string) (spellLocale, error) {
	s.mu.Lock()
	l, ok := s.locales[tag]
	s.mu.Unlock()
	if ok {
		return l, nil
	}
	l, err := s.resolve(tag)
	if err != nil {
		return l, err
	}
	s.mu.Lock()
	if len(s.locales) < localeCacheSize {
		s.locales[tag] = l
	}
	s.mu.Unlock()
	return l, nil
}

func (s *Spellout) resolve(tag string) (spellLocale, error) {
	var lang *SpellPack
	if l := language(tag); l != "" {
		var err error
		if lang, err = s.lang(l); err != nil {
			return spellLocale{}, err
		}
	}
	chain := s.locate(chain(tag, lang), lang)
	e := &env{sym: latinSymbols}
	for _, c := range chain {
		if _, ok := c.p.symbols[c.locale]; ok {
			sym, err := s.symbolsOf(c.p, c.locale)
			if err != nil {
				return spellLocale{}, err
			}
			e.sym = sym
			break
		}
	}
	for _, c := range chain {
		if _, ok := c.p.plurals[c.locale]; ok {
			p, err := s.pluralsOf(c.p, c.locale)
			if err != nil {
				return spellLocale{}, err
			}
			e.plurals = p
			break
		}
	}
	l := spellLocale{env: e}
	for _, name := range ruleFileNames {
		for _, c := range chain {
			key := c.locale + "/" + name
			if _, ok := c.p.rules[key]; !ok {
				continue
			}
			if name == "spellout" {
				if c.locale == "root" {
					break
				}
				l.data = c.locale
			}
			l.keys = append(l.keys, ruleKey{key, c.p})
			break
		}
	}
	return l, nil
}

func (s *Spellout) spell(l spellLocale) (*ruleFile, error) {
	if l.data == "" {
		return nil, nil
	}
	return s.compiled(l.keys[0])
}

func (s *Spellout) ruleSet(l spellLocale, name string) (*ruleSet, gen.ValueProblem, error) {
	if name == "" {
		spell, err := s.spell(l)
		if spell == nil {
			return nil, ProblemUnsupportedLocale, err
		}
		return spell.defaultSet, "", nil
	}
	name = "%" + strings.TrimPrefix(name, "%")
	for _, key := range l.keys {
		f, err := s.compiled(key)
		if err != nil {
			return nil, "", err
		}
		if set := f.byName[name]; set != nil && set.public() {
			return set, "", nil
		}
	}
	if l.data == "" {
		return nil, ProblemUnsupportedLocale, nil
	}
	return nil, ProblemUnknownRuleSet, nil
}

func textProblem(p gen.ValueProblem) gen.TextResult {
	return gen.TextResult{Problem: gen.NewOptValueProblem(p)}
}

func (s *Spellout) Spell(req *gen.SpellRequest) ([]gen.TextResult, error) {
	l, err := s.locale(req.Locale)
	if err != nil {
		return nil, err
	}
	set, problem, err := s.ruleSet(l, req.RuleSet.Or(""))
	if err != nil {
		return nil, err
	}
	out := make([]gen.TextResult, len(req.Values))
	for i, v := range req.Values {
		if problem != "" {
			out[i] = textProblem(problem)
		} else {
			out[i] = spellOne(set, l.env, string(v))
		}
	}
	return out, nil
}

func spellOne(set *ruleSet, e *env, value string) gen.TextResult {
	var buf [32]byte
	num, p := parseNumber(value, buf[:0])
	if p != "" {
		return textProblem(p)
	}
	t := textBuf{env: e}
	if num.exp >= 0 && len(num.digits)+num.exp <= 18 {
		var n int64
		for _, c := range num.digits {
			n = n*10 + int64(c-'0')
		}
		n *= power(10, num.exp)
		if num.neg {
			n = -n
		}
		if err := set.formatInt(n, &t, 0, 0); err != nil {
			return textProblem(ProblemOutOfRange)
		}
		return gen.TextResult{Text: gen.NewOptString(string(t.b))}
	}
	d, _ := ParseDecimal(value)
	x := decimalRat(&d)
	var err error
	if x.IsInt() {
		n, ok := int64Of(x.Num())
		if !ok || n == math.MinInt64 {
			return textProblem(ProblemOutOfRange)
		}
		err = set.formatInt(n, &t, 0, 0)
	} else {
		whole, ok := truncate(x)
		// Without a -x rule the sign is carried by the integer part (truncRat, unlike ICU4J 78.3), which a number between -1 and 0
		// does not have.
		if !ok || x.Sign() < 0 && whole == 0 && set.nonNumerical[negativeIndex] == nil {
			return textProblem(ProblemOutOfRange)
		}
		err = set.formatRat(x, &t, 0, 0)
	}
	if err != nil {
		return textProblem(ProblemOutOfRange)
	}
	return gen.TextResult{Text: gen.NewOptString(string(t.b))}
}

func (s *Spellout) Read(req *gen.ReadRequest) ([]gen.NumberResult, error) {
	l, err := s.locale(req.Locale)
	if err != nil {
		return nil, err
	}
	var sets []*ruleSet
	var problem gen.ValueProblem
	if name, ok := req.RuleSet.Get(); ok {
		var set *ruleSet
		if set, problem, err = s.ruleSet(l, name); set != nil {
			sets = append(sets, set)
		}
	} else {
		var spell *ruleFile
		if spell, err = s.spell(l); spell == nil {
			problem = ProblemUnsupportedLocale
		} else {
			for i := len(spell.sets) - 1; i >= 0; i-- {
				if set := spell.sets[i]; set.public() && set.parseable {
					sets = append(sets, set)
				}
			}
		}
	}
	if err != nil {
		return nil, err
	}
	out := make([]gen.NumberResult, len(req.Values))
	for i, v := range req.Values {
		if problem != "" {
			out[i] = numberProblem(problem)
		} else {
			out[i] = readOne(sets, l.env, v)
		}
	}
	return out, nil
}

func numberProblem(p gen.ValueProblem) gen.NumberResult {
	return gen.NumberResult{Problem: gen.NewOptValueProblem(p)}
}

func readOne(sets []*ruleSet, e *env, text string) gen.NumberResult {
	best := parsed{v: ratZero}
	for _, set := range sets {
		if p := set.parse(text, math.MaxFloat64, 0, 0, e); p.n > best.n {
			best = p
		}
		if best.n == len(text) {
			break
		}
	}
	if text == "" || best.n != len(text) {
		return numberProblem(ProblemNotRecognized)
	}
	n, _ := Precision{Mode: gen.RoundingModeHalfEven}.write(best.v)
	return gen.NumberResult{Number: gen.NewOptString(n)}
}

func (s *Spellout) Describe(tag string) (gen.SpelloutResult, error) {
	l, err := s.locale(tag)
	if err != nil {
		return gen.SpelloutResult{}, err
	}
	spell, err := s.spell(l)
	if err != nil || spell == nil {
		return gen.SpelloutResult{Problem: gen.NewOptValueProblem(ProblemUnsupportedLocale)}, err
	}
	r := gen.SpelloutResult{Locale: gen.NewOptString(l.data), DefaultRuleSet: gen.NewOptString(strings.TrimPrefix(spell.defaultSet.name, "%"))}
	for _, key := range l.keys {
		f, err := s.compiled(key)
		if err != nil {
			return gen.SpelloutResult{}, err
		}
		for _, set := range f.sets {
			if set.public() {
				r.RuleSets = append(r.RuleSets, strings.TrimPrefix(set.name, "%"))
			}
		}
	}
	return r, nil
}
