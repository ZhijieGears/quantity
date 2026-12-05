package ops

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/ZhijieGears/quantity/gen"
)

type SpelloutRow struct {
	Kind, Locale, Name, Text string
}

var ruleFileNames = []string{"spellout", "ordinal", "numbering"}

type Spellout struct {
	rules   map[string]string
	plurals map[string]*pluralRules
	symbols map[string]*numberSymbols
	parents map[string]string
	scripts map[string]string

	mu      sync.Mutex
	files   map[string]*ruleFile
	locales map[string]spellLocale
}

const localeCacheSize = 4096

func NewSpellout(rows []SpelloutRow) (*Spellout, error) {
	s := &Spellout{
		rules: map[string]string{}, plurals: map[string]*pluralRules{}, symbols: map[string]*numberSymbols{},
		parents: map[string]string{}, scripts: map[string]string{}, files: map[string]*ruleFile{},
		locales: map[string]spellLocale{},
	}
	for _, r := range rows {
		switch r.Kind {
		case "rules":
			s.rules[r.Locale+"/"+r.Name] = r.Text
		case "plural":
			rules, err := parsePluralRules(r.Text)
			if err != nil {
				return nil, fmt.Errorf("plural rules of %s: %w", r.Locale, err)
			}
			p := s.plurals[r.Locale]
			if p == nil {
				p = &pluralRules{}
				s.plurals[r.Locale] = p
			}
			if r.Name == "ordinal" {
				p.ordinal = rules
			} else {
				p.cardinal = rules
			}
		case "symbols":
			f := strings.SplitN(r.Text, "\n", 4)
			if len(f) != 4 {
				return nil, fmt.Errorf("number symbols of %s: %q", r.Locale, r.Text)
			}
			s.symbols[r.Locale] = newNumberSymbols(f[0], f[1], f[2], f[3])
		case "parent":
			s.parents[r.Locale] = r.Name
		case "likely":
			s.scripts[r.Locale] = r.Name
		}
	}
	return s, nil
}

func isAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i] | 0x20; c < 'a' || c > 'z' {
			return false
		}
	}
	return s != ""
}

// chain gives the locales to look in for a BCP 47 tag, most specific first, ending with root: the script is added
// from the likely subtags when it is not the language's default (zh-TW is zh-Hant-TW), then the parent locales of
// CLDR, else the tag without its last subtag (UTS #35 part 1 section 4.1).
func (s *Spellout) chain(tag string) []string {
	parts := strings.FieldsFunc(tag, func(r rune) bool { return r == '-' || r == '_' })
	if len(parts) == 0 || !isAlpha(parts[0]) || len(parts[0]) < 2 || len(parts[0]) > 8 {
		return nil
	}
	lang := strings.ToLower(parts[0])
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
		script = s.scripts[lang+"-"+region]
	}
	if script == s.scripts[lang] {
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
		switch p, ok := s.parents[id]; {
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

func firstIn[T any](chain []string, m map[string]T) (string, T) {
	for _, l := range chain {
		if v, ok := m[l]; ok {
			return l, v
		}
	}
	var zero T
	return "", zero
}

func (s *Spellout) file(chain []string, name string) (*ruleFile, string, error) {
	data := ""
	for _, l := range chain {
		if _, ok := s.rules[l+"/"+name]; ok {
			data = l
			break
		}
	}
	if data == "" {
		return nil, "", nil
	}
	symLocale, sym := firstIn(chain, s.symbols)
	if sym == nil {
		sym = latinSymbols
	}
	plurLocale, plur := firstIn(chain, s.plurals)
	key := data + "/" + name + "|" + symLocale + "|" + plurLocale
	s.mu.Lock()
	defer s.mu.Unlock()
	if f, ok := s.files[key]; ok {
		return f, data, nil
	}
	f, err := parseRuleFile(s.rules[data+"/"+name], plur, sym)
	if err != nil {
		return nil, "", fmt.Errorf("rules %s of %s: %w", name, data, err)
	}
	s.files[key] = f
	return f, data, nil
}

type spellLocale struct {
	data  string
	spell *ruleFile
	files []*ruleFile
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
	chain := s.chain(tag)
	var l spellLocale
	for _, name := range ruleFileNames {
		f, data, err := s.file(chain, name)
		if err != nil {
			return l, err
		}
		if f == nil || name == "spellout" && data == "root" {
			continue
		}
		if name == "spellout" {
			l.data, l.spell = data, f
		}
		l.files = append(l.files, f)
	}
	return l, nil
}

func (l spellLocale) ruleSet(name string) (*ruleSet, gen.ValueProblem) {
	if name == "" {
		if l.spell == nil {
			return nil, ProblemUnsupportedLocale
		}
		return l.spell.defaultSet, ""
	}
	name = "%" + strings.TrimPrefix(name, "%")
	for _, f := range l.files {
		if set := f.byName[name]; set != nil && set.public() {
			return set, ""
		}
	}
	if l.spell == nil {
		return nil, ProblemUnsupportedLocale
	}
	return nil, ProblemUnknownRuleSet
}

func textProblem(p gen.ValueProblem) gen.TextResult {
	return gen.TextResult{Problem: gen.NewOptValueProblem(p)}
}

func (s *Spellout) Spell(req *gen.SpellRequest) ([]gen.TextResult, error) {
	l, err := s.locale(req.Locale)
	if err != nil {
		return nil, err
	}
	set, problem := l.ruleSet(req.RuleSet.Or(""))
	out := make([]gen.TextResult, len(req.Values))
	for i, v := range req.Values {
		if problem != "" {
			out[i] = textProblem(problem)
		} else {
			out[i] = spellOne(set, string(v))
		}
	}
	return out, nil
}

func spellOne(set *ruleSet, value string) gen.TextResult {
	var buf [32]byte
	num, p := parseNumber(value, buf[:0])
	if p != "" {
		return textProblem(p)
	}
	var t textBuf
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
	switch name, ok := req.RuleSet.Get(); {
	case ok:
		var set *ruleSet
		if set, problem = l.ruleSet(name); set != nil {
			sets = append(sets, set)
		}
	case l.spell == nil:
		problem = ProblemUnsupportedLocale
	default:
		for i := len(l.spell.sets) - 1; i >= 0; i-- {
			if set := l.spell.sets[i]; set.public() && set.parseable {
				sets = append(sets, set)
			}
		}
	}
	out := make([]gen.NumberResult, len(req.Values))
	for i, v := range req.Values {
		if problem != "" {
			out[i] = numberProblem(problem)
		} else {
			out[i] = readOne(sets, v)
		}
	}
	return out, nil
}

func numberProblem(p gen.ValueProblem) gen.NumberResult {
	return gen.NumberResult{Problem: gen.NewOptValueProblem(p)}
}

func readOne(sets []*ruleSet, text string) gen.NumberResult {
	best := parsed{v: ratZero}
	for _, set := range sets {
		if p := set.parse(text, math.MaxFloat64, 0, 0); p.n > best.n {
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
	if err != nil || l.spell == nil {
		return gen.SpelloutResult{Problem: gen.NewOptValueProblem(ProblemUnsupportedLocale)}, err
	}
	r := gen.SpelloutResult{Locale: gen.NewOptString(l.data), DefaultRuleSet: gen.NewOptString(strings.TrimPrefix(l.spell.defaultSet.name, "%"))}
	for _, f := range l.files {
		for _, set := range f.sets {
			if set.public() {
				r.RuleSets = append(r.RuleSets, strings.TrimPrefix(set.name, "%"))
			}
		}
	}
	return r, nil
}
