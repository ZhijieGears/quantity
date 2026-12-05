package ops

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// The rule syntax and its meaning follow RuleBasedNumberFormat of ICU4J 78.3 (NFRule, NFRuleSet, NFSubstitution):
// the rule files of CLDR are written for it, and its results are what the cases check against.

const (
	negativeRule         int64 = -1
	improperFractionRule int64 = -2
	properFractionRule   int64 = -3
	defaultRule          int64 = -4
	infinityRule         int64 = -5
	nanRule              int64 = -6
)

const (
	negativeIndex = iota
	improperIndex
	properIndex
	defaultIndex
	infinityIndex
	nanIndex
)

// recursionLimit is RECURSION_LIMIT of NFRuleSet in ICU4J 78.3.
const recursionLimit = 64

var (
	errRecursion = errors.New("rule recursion limit exceeded")
	errNoRule    = errors.New("no rule for the number")
)

type ruleFile struct {
	sets       []*ruleSet
	byName     map[string]*ruleSet
	defaultSet *ruleSet
}

type env struct {
	sym     *numberSymbols
	plurals *pluralRules
}

type ruleSet struct {
	name          string
	parseable     bool
	rules         []*rbnfRule
	nonNumerical  [6]*rbnfRule
	fractionRules []*rbnfRule
	fraction      bool
	file          *ruleFile
}

type rbnfRule struct {
	base       int64
	radix      int64
	exponent   int32
	point      byte
	text       string
	plural     *pluralPattern
	sub1, sub2 *substitution
}

type pluralPattern struct {
	ordinal bool
	keys    []string
	texts   []string
}

func (p *pluralPattern) form(rules *pluralRules, n int64) string {
	key := rules.selectFor(p.ordinal, n)
	other := ""
	for i, k := range p.keys {
		if k == key {
			return p.texts[i]
		}
		if k == "other" {
			other = p.texts[i]
		}
	}
	return other
}

func parsePluralPattern(kind, s string) (*pluralPattern, error) {
	p := &pluralPattern{}
	switch kind {
	case "cardinal":
	case "ordinal":
		p.ordinal = true
	default:
		return nil, fmt.Errorf("unknown plural type %q", kind)
	}
	for {
		s = strings.TrimLeft(s, " ")
		if s == "" {
			return p, nil
		}
		open := strings.IndexByte(s, '{')
		end := strings.IndexByte(s, '}')
		if open < 0 || end < open {
			return nil, fmt.Errorf("bad plural pattern %q", s)
		}
		p.keys = append(p.keys, strings.TrimSpace(s[:open]))
		p.texts = append(p.texts, s[open+1:end])
		s = s[end+1:]
	}
}

func isPatternWhite(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x85, 0x200e, 0x200f, 0x2028, 0x2029:
		return true
	}
	return false
}

func trimPatternWhite(s string) string { return strings.TrimLeftFunc(s, isPatternWhite) }

// stripWhitespace drops pattern white space and empty rules at the start of every rule, as stripWhitespace of
// RuleBasedNumberFormat of ICU4J 78.3 does.
func stripWhitespace(s string) string {
	var b strings.Builder
	for s != "" {
		s = strings.TrimLeftFunc(s, func(r rune) bool { return isPatternWhite(r) || r == ';' })
		p := strings.IndexByte(s, ';')
		if p < 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:p+1])
		s = s[p+1:]
	}
	return b.String()
}

func extractSpecial(s, name string) string {
	lp := strings.Index(s, name)
	if lp < 0 || lp != 0 && s[lp-1] != ';' {
		return s
	}
	end := strings.Index(s[lp:], ";%")
	if end < 0 {
		return s[:lp]
	}
	return s[:lp] + s[lp+end+1:]
}

func parseRuleFile(text string) (*ruleFile, error) {
	f := &ruleFile{byName: map[string]*ruleSet{}}
	s := stripWhitespace(text)
	s = extractSpecial(s, "%%lenient-parse:")
	s = extractSpecial(s, "%%post-process:")
	var descriptions []string
	for s != "" {
		p := strings.Index(s, ";%")
		if p < 0 {
			descriptions = append(descriptions, s)
			break
		}
		descriptions = append(descriptions, s[:p+1])
		s = s[p+1:]
	}
	for i, d := range descriptions {
		set := &ruleSet{name: "%default", parseable: true, file: f}
		if strings.HasPrefix(d, "%") {
			colon := strings.IndexByte(d, ':')
			if colon < 2 {
				return nil, fmt.Errorf("bad rule set name in %.40q", d)
			}
			set.name = strings.Clone(d[:colon])
			if n, ok := strings.CutSuffix(set.name, "@noparse"); ok {
				set.name, set.parseable = n, false
			}
			descriptions[i] = trimPatternWhite(d[colon+1:])
		}
		f.sets = append(f.sets, set)
		f.byName[set.name] = set
		if !strings.HasPrefix(set.name, "%%") && (f.defaultSet == nil && set.name == "%spellout-numbering" ||
			set.name == "%digits-ordinal" || set.name == "%duration") {
			f.defaultSet = set
		}
	}
	if f.defaultSet == nil {
		for i := len(f.sets) - 1; i >= 0; i-- {
			if !strings.HasPrefix(f.sets[i].name, "%%") {
				f.defaultSet = f.sets[i]
				break
			}
		}
	}
	if f.defaultSet == nil && len(f.sets) > 0 {
		f.defaultSet = f.sets[len(f.sets)-1]
	}
	for i, set := range f.sets {
		if err := set.parseRules(descriptions[i]); err != nil {
			return nil, fmt.Errorf("%s: %w", set.name, err)
		}
	}
	return f, nil
}

func (s *ruleSet) public() bool { return !strings.HasPrefix(s.name, "%%") }

func (s *ruleSet) parseRules(description string) error {
	var rules []*rbnfRule
	var predecessor *rbnfRule
	for description != "" {
		p := strings.IndexByte(description, ';')
		if p < 0 {
			p = len(description)
		}
		var err error
		if rules, err = s.makeRules(description[:p], predecessor, rules); err != nil {
			return err
		}
		if len(rules) > 0 {
			predecessor = rules[len(rules)-1]
		}
		description = description[min(p+1, len(description)):]
	}
	var next int64
	for _, r := range rules {
		if r.base == 0 {
			r.setBase(next)
		} else {
			if r.base < next {
				return fmt.Errorf("rules are not in order: %d after %d", r.base, next)
			}
			next = r.base
		}
		if !s.fraction {
			next++
		}
	}
	s.rules = rules
	return nil
}

func power(base int64, exponent int) int64 {
	result := int64(1)
	for exponent > 0 {
		if exponent&1 == 1 {
			result *= base
		}
		base *= base
		exponent >>= 1
	}
	return result
}

func (r *rbnfRule) setBase(v int64) {
	r.base, r.radix = v, 10
	if v >= 1 {
		r.exponent = r.expectedExponent()
	} else {
		r.exponent = 0
	}
}

func (r *rbnfRule) expectedExponent() int32 {
	if r.radix == 0 || r.base < 1 {
		return 0
	}
	e := int32(math.Log(float64(r.base)) / math.Log(float64(r.radix)))
	if power(r.radix, int(e)+1) <= r.base {
		return e + 1
	}
	return e
}

func (r *rbnfRule) divisor() int64 { return power(r.radix, int(r.exponent)) }

func (s *ruleSet) newRule(description string) (*rbnfRule, error) {
	r := &rbnfRule{radix: 10}
	if p := strings.IndexByte(description, ':'); p >= 0 {
		descriptor := description[:p]
		description = trimPatternWhite(description[p+1:])
		if err := r.parseDescriptor(descriptor); err != nil {
			return nil, err
		}
	}
	r.text = strings.TrimPrefix(description, "'")
	return r, nil
}

func (r *rbnfRule) parseDescriptor(d string) error {
	if d == "" {
		return errors.New("empty rule descriptor")
	}
	first, last := d[0], d[len(d)-1]
	switch {
	case first >= '0' && first <= '9' && last != 'x':
		var v int64
		p := 0
		var c byte
		readNumber := func() error {
			v = 0
			for ; p < len(d); p++ {
				c = d[p]
				switch {
				case c >= '0' && c <= '9':
					v = v*10 + int64(c-'0')
				case c == '/' || c == '>':
					return nil
				case c == ',' || c == '.' || isPatternWhite(rune(c)):
				default:
					return fmt.Errorf("illegal character %q in rule descriptor %q", c, d)
				}
			}
			c = 0
			return nil
		}
		if err := readNumber(); err != nil {
			return err
		}
		r.setBase(v)
		if c == '/' {
			p++
			if err := readNumber(); err != nil {
				return err
			}
			if v == 0 {
				return fmt.Errorf("rule %q has a radix of 0", d)
			}
			r.radix = v
			r.exponent = r.expectedExponent()
		}
		for ; c == '>' && p < len(d); p++ {
			if d[p] != '>' || r.exponent == 0 {
				return fmt.Errorf("illegal character in rule descriptor %q", d)
			}
			r.exponent--
		}
	case d == "-x":
		r.setBase(negativeRule)
	case len(d) == 3 && first == '0' && last == 'x':
		r.setBase(properFractionRule)
		r.point = d[1]
	case len(d) == 3 && first == 'x' && last == 'x':
		r.setBase(improperFractionRule)
		r.point = d[1]
	case len(d) == 3 && first == 'x' && last == '0':
		r.setBase(defaultRule)
		r.point = d[1]
	case d == "NaN":
		r.setBase(nanRule)
	case d == "Inf":
		r.setBase(infinityRule)
	}
	return nil
}

func (s *ruleSet) makeRules(description string, predecessor *rbnfRule, list []*rbnfRule) ([]*rbnfRule, error) {
	r1, err := s.newRule(description)
	if err != nil {
		return nil, err
	}
	description = r1.text
	b1 := strings.IndexByte(description, '[')
	b2 := -1
	if b1 >= 0 {
		b2 = strings.IndexByte(description, ']')
	}
	if b2 < 0 || b1 > b2 || r1.base == properFractionRule || r1.base == negativeRule || r1.base == infinityRule ||
		r1.base == nanRule {
		if err := r1.extractSubstitutions(s, description, predecessor); err != nil {
			return nil, err
		}
	} else {
		var r2 *rbnfRule
		orElse := strings.IndexByte(description, '|')
		mod := power(r1.radix, int(r1.exponent))
		if r1.base > 0 && mod == 0 {
			return nil, errors.New("rule value out of range")
		}
		if r1.base > 0 && r1.base%mod == 0 || r1.base == improperFractionRule || r1.base == defaultRule {
			r2 = &rbnfRule{radix: 10}
			switch {
			case r1.base >= 0:
				r2.base = r1.base
				if !s.fraction {
					r1.base++
				}
			case r1.base == improperFractionRule:
				r2.base = properFractionRule
			case r1.base == defaultRule:
				r2.base = r1.base
				r1.base = improperFractionRule
			}
			r2.radix, r2.exponent = r1.radix, r1.exponent
			t := description[:b1]
			if orElse >= 0 {
				t += description[orElse+1 : b2]
			}
			t += description[b2+1:]
			if err := r2.extractSubstitutions(s, t, predecessor); err != nil {
				return nil, err
			}
		}
		t := description[:b1]
		if orElse >= 0 {
			t += description[b1+1 : orElse]
		} else {
			t += description[b1+1 : b2]
		}
		t += description[b2+1:]
		if err := r1.extractSubstitutions(s, t, predecessor); err != nil {
			return nil, err
		}
		if r2 != nil {
			if r2.base >= 0 {
				list = append(list, r2)
			} else {
				s.setNonNumerical(r2)
			}
		}
	}
	if r1.base >= 0 {
		list = append(list, r1)
	} else {
		s.setNonNumerical(r1)
	}
	return list, nil
}

func (s *ruleSet) setNonNumerical(r *rbnfRule) {
	switch r.base {
	case negativeRule:
		s.nonNumerical[negativeIndex] = r
	case improperFractionRule:
		s.setBestFraction(improperIndex, r)
	case properFractionRule:
		s.setBestFraction(properIndex, r)
	case defaultRule:
		s.setBestFraction(defaultIndex, r)
	case infinityRule:
		s.nonNumerical[infinityIndex] = r
	case nanRule:
		s.nonNumerical[nanIndex] = r
	}
}

// setBestFraction, as setBestFractionRule of ICU4J 78.3 NFRuleSet, keeps, of the fraction rules of one kind (x.x and x,x), the one whose decimal point is the
// locale's, or else the first.
func (s *ruleSet) setBestFraction(i int, r *rbnfRule) {
	s.fractionRules = append(s.fractionRules, r)
	if s.nonNumerical[i] == nil {
		s.nonNumerical[i] = r
	}
}

// nonNumericalFor gives the non-numerical rule at i; of the fraction rules, the last whose decimal point is the
// locale's, else the first, as setBestFractionRule of ICU4J 78.3 NFRuleSet keeps.
func (s *ruleSet) nonNumericalFor(i int, e *env) *rbnfRule {
	r := s.nonNumerical[i]
	if r == nil || i != improperIndex && i != properIndex && i != defaultIndex {
		return r
	}
	for _, f := range s.fractionRules {
		if f.base == r.base && e.sym.decimal == string(f.point) {
			r = f
		}
	}
	return r
}

func (r *rbnfRule) extractSubstitutions(owner *ruleSet, text string, predecessor *rbnfRule) error {
	r.text = strings.Clone(text)
	var err error
	if r.sub1, err = r.extractSubstitution(owner, predecessor); err != nil {
		return err
	}
	if r.sub1 != nil {
		if r.sub2, err = r.extractSubstitution(owner, predecessor); err != nil {
			return err
		}
	}
	start := strings.Index(r.text, "$(")
	if start < 0 {
		return nil
	}
	end := strings.Index(r.text[start:], ")$")
	if end < 0 {
		return nil
	}
	end += start
	comma := strings.IndexByte(r.text[start:], ',')
	if comma < 0 {
		return fmt.Errorf("rule %q has no plural type", r.text)
	}
	comma += start
	r.plural, err = parsePluralPattern(r.text[start+2:comma], strings.Clone(r.text[comma+1:end]))
	return err
}

var rulePrefixes = []string{"<<", "<%", "<#", "<0", ">>", ">%", ">#", ">0", "=%", "=#", "=0"}

func (r *rbnfRule) extractSubstitution(owner *ruleSet, predecessor *rbnfRule) (*substitution, error) {
	start := -1
	for _, p := range rulePrefixes {
		if i := strings.Index(r.text, p); i >= 0 && (start < 0 || i < start) {
			start = i
		}
	}
	if start < 0 {
		return nil, nil
	}
	var end int
	if strings.HasPrefix(r.text[start:], ">>>") {
		end = start + 2
	} else {
		c := r.text[start]
		end = strings.IndexByte(r.text[start+1:], c)
		if end < 0 {
			return nil, nil
		}
		end += start + 1
		if c == '<' && end < len(r.text)-1 && r.text[end+1] == c {
			end++
		}
	}
	sub, err := makeSubstitution(start, r, predecessor, owner, r.text[start:end+1])
	if err != nil {
		return nil, err
	}
	r.text = r.text[:start] + r.text[end+1:]
	return sub, nil
}

func (r *rbnfRule) hasModulus() bool {
	return r.sub1 != nil && r.sub1.kind == subModulus || r.sub2 != nil && r.sub2.kind == subModulus
}

func (r *rbnfRule) shouldRollBack(n int64) bool {
	if !r.hasModulus() {
		return false
	}
	d := r.divisor()
	return n%d == 0 && r.base%d != 0
}

type subKind uint8

const (
	subSame subKind = iota
	subMultiplier
	subModulus
	subIntegral
	subFractional
	subAbsolute
	subNumerator
)

type substitution struct {
	kind      subKind
	byDigits  bool
	useSpaces bool
	withZeros bool
	pos       int
	set       *ruleSet
	format    *numberFormat
	owner     *rbnfRule
	ruleToUse *rbnfRule
}

// denominator is the owning rule's base value, as NumeratorSubstitution of ICU4J 78.3 takes it.
func (sub *substitution) denominator() int64 { return sub.owner.base }

func makeSubstitution(pos int, r, predecessor *rbnfRule, owner *ruleSet, d string) (*substitution, error) {
	sub := &substitution{pos: pos, owner: r}
	fractionRule := r.base == improperFractionRule || r.base == properFractionRule || r.base == defaultRule
	switch d[0] {
	case '<':
		switch {
		case r.base == negativeRule:
			return nil, errors.New("<< in a negative-number rule")
		case fractionRule:
			sub.kind = subIntegral
		case owner.fraction:
			sub.kind = subNumerator
			sub.withZeros = strings.HasSuffix(d, "<<")
			if sub.withZeros {
				d = d[:len(d)-1]
			}
		default:
			sub.kind = subMultiplier
		}
	case '>':
		switch {
		case r.base == negativeRule:
			sub.kind = subAbsolute
		case fractionRule:
			sub.kind = subFractional
		case owner.fraction:
			return nil, errors.New(">> in a fraction rule set")
		default:
			sub.kind = subModulus
			if d == ">>>" {
				sub.ruleToUse = predecessor
			}
		}
	case '=':
		if d == "==" {
			return nil, errors.New("== is not a substitution")
		}
		sub.kind = subSame
	}
	inner := d
	switch {
	case len(d) >= 2 && d[0] == d[len(d)-1]:
		inner = d[1 : len(d)-1]
	case d != "":
		return nil, fmt.Errorf("bad substitution %q", d)
	}
	switch {
	case inner == "" && sub.kind == subNumerator:
		sub.set = owner.file.defaultSet
	case inner == "":
		sub.set = owner
	case inner[0] == '%':
		sub.set = owner.file.byName[inner]
		if sub.set == nil {
			return nil, fmt.Errorf("no rule set %s", inner)
		}
	case inner[0] == '#' || inner[0] == '0':
		sub.format = newNumberFormat(inner)
	case inner[0] == '>':
		sub.set = owner
	default:
		return nil, fmt.Errorf("bad substitution %q", d)
	}
	if sub.kind == subFractional {
		if d == ">>" || d == ">>>" || sub.set == owner {
			sub.byDigits, sub.useSpaces = true, d != ">>>"
		} else {
			if sub.set == nil {
				return nil, errors.New("fraction substitution without a rule set")
			}
			sub.useSpaces = true
			sub.set.fraction = true
		}
	}
	return sub, nil
}
