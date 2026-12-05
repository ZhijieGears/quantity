package ops

import (
	"math/big"
	"strings"
)

type textBuf struct {
	b   []byte
	env *env
}

func (t *textBuf) insert(pos int, s string) {
	if s == "" {
		return
	}
	t.b = append(t.b, s...)
	copy(t.b[pos+len(s):], t.b[pos:len(t.b)-len(s)])
	copy(t.b[pos:], s)
}

func (s *ruleSet) formatInt(n int64, t *textBuf, pos, depth int) error {
	if depth >= recursionLimit {
		return errRecursion
	}
	r := s.findNormalRule(n)
	if r == nil {
		return errNoRule
	}
	return r.formatInt(n, t, pos, depth+1)
}

func (s *ruleSet) formatRat(x *big.Rat, t *textBuf, pos, depth int) error {
	if depth >= recursionLimit {
		return errRecursion
	}
	r := s.findRule(x, t.env)
	if r == nil {
		return errNoRule
	}
	return r.formatRat(x, t, pos, depth+1)
}

func (s *ruleSet) findRule(x *big.Rat, e *env) *rbnfRule {
	if s.fraction {
		return s.findFractionRule(x)
	}
	if x.Sign() < 0 {
		if r := s.nonNumerical[negativeIndex]; r != nil {
			return r
		}
		x = new(big.Rat).Neg(x)
	}
	if !x.IsInt() {
		if r := s.nonNumericalFor(properIndex, e); x.Cmp(ratOne) < 0 && r != nil {
			return r
		}
		if r := s.nonNumericalFor(improperIndex, e); r != nil {
			return r
		}
	}
	if r := s.nonNumericalFor(defaultIndex, e); r != nil {
		return r
	}
	n, ok := roundHalfUp(x)
	if !ok {
		return nil
	}
	return s.findNormalRule(n)
}

func (s *ruleSet) findNormalRule(n int64) *rbnfRule {
	if s.fraction {
		return s.findFractionRule(new(big.Rat).SetInt64(n))
	}
	if n < 0 {
		if r := s.nonNumerical[negativeIndex]; r != nil {
			return r
		}
		n = -n
	}
	if len(s.rules) == 0 {
		return s.nonNumerical[defaultIndex]
	}
	lo, hi := 0, len(s.rules)
	for lo < hi {
		mid := (lo + hi) / 2
		switch b := s.rules[mid].base; {
		case b == n:
			return s.rules[mid]
		case b > n:
			hi = mid
		default:
			lo = mid + 1
		}
	}
	if hi == 0 {
		return nil
	}
	r := s.rules[hi-1]
	if r.shouldRollBack(n) {
		if hi == 1 {
			return nil
		}
		r = s.rules[hi-2]
	}
	return r
}

func gcd(x, y int64) int64 {
	for y != 0 {
		x, y = y, x%y
	}
	return x
}

// findFractionRule picks, in a fraction rule set, the rule whose base value as a denominator comes closest to the
// number, with the arithmetic of findFractionRuleSetRule of ICU4J 78.3 NFRuleSet (64-bit, wrapping).
func (s *ruleSet) findFractionRule(x *big.Rat) *rbnfRule {
	lcm := s.rules[0].base
	for _, r := range s.rules[1:] {
		lcm = lcm / gcd(lcm, r.base) * r.base
	}
	numerator, _ := roundHalfUp(new(big.Rat).Mul(x, new(big.Rat).SetInt64(lcm)))
	difference := int64(1<<63 - 1)
	winner := 0
	for i, r := range s.rules {
		d := numerator * r.base % lcm
		if lcm-d < d {
			d = lcm - d
		}
		if d < difference {
			difference, winner = d, i
			if d == 0 {
				break
			}
		}
	}
	if winner+1 < len(s.rules) && s.rules[winner+1].base == s.rules[winner].base {
		if v, _ := roundHalfUp(new(big.Rat).Mul(x, new(big.Rat).SetInt64(s.rules[winner].base))); v < 1 || v >= 2 {
			winner++
		}
	}
	return s.rules[winner]
}

func (r *rbnfRule) insertText(t *textBuf, pos int, plural func() int64) (start, offset int) {
	if r.plural == nil {
		t.insert(pos, r.text)
		return len(r.text), 0
	}
	start = strings.Index(r.text, "$(")
	end := start + strings.Index(r.text[start:], ")$")
	initial := len(t.b)
	t.insert(pos, r.text[end+2:])
	t.insert(pos, r.plural.form(t.env.plurals, plural()))
	t.insert(pos, r.text[:start])
	return start, len(r.text) - (len(t.b) - initial)
}

func (r *rbnfRule) formatInt(n int64, t *textBuf, pos, depth int) error {
	start, offset := r.insertText(t, pos, func() int64 { return n / r.divisor() })
	for _, sub := range [2]*substitution{r.sub2, r.sub1} {
		if sub == nil {
			continue
		}
		p := pos
		if sub.pos > start {
			p -= offset
		}
		if err := sub.formatInt(n, t, p, depth); err != nil {
			return err
		}
	}
	return nil
}

func (r *rbnfRule) formatRat(x *big.Rat, t *textBuf, pos, depth int) error {
	start, offset := r.insertText(t, pos, func() int64 {
		d := new(big.Rat).SetInt64(r.divisor())
		if x.Sign() >= 0 && x.Cmp(ratOne) < 0 {
			v, _ := roundHalfUp(d.Mul(d, x))
			return v
		}
		v, _ := truncate(d.Quo(x, d))
		return v
	})
	for _, sub := range [2]*substitution{r.sub2, r.sub1} {
		if sub == nil {
			continue
		}
		p := pos
		if sub.pos > start {
			p -= offset
		}
		if err := sub.formatRat(x, t, p, depth); err != nil {
			return err
		}
	}
	return nil
}

func (sub *substitution) divisor() int64 { return sub.owner.divisor() }

func (sub *substitution) transformInt(n int64) int64 {
	switch sub.kind {
	case subMultiplier:
		return n / sub.divisor()
	case subModulus:
		return n % sub.divisor()
	case subFractional:
		return 0
	case subAbsolute:
		if n < 0 {
			return -n
		}
		return n
	case subNumerator:
		v, _ := roundHalfUp(new(big.Rat).SetFrac64(n*sub.denominator(), 1))
		return v
	case subSame, subIntegral:
	}
	return n
}

func (sub *substitution) transformRat(x *big.Rat) *big.Rat {
	d := new(big.Rat).SetInt64(sub.divisor())
	switch sub.kind {
	case subMultiplier:
		q := d.Quo(x, d)
		if sub.set != nil || sub.owner.hasModulus() {
			return floorRat(q)
		}
		return q
	case subModulus:
		q := new(big.Rat).Quo(x, d)
		v, _ := truncate(q)
		return q.Sub(x, d.Mul(d, new(big.Rat).SetInt64(v)))
	case subIntegral:
		return truncRat(x)
	case subFractional:
		return new(big.Rat).Sub(x, truncRat(x))
	case subAbsolute:
		return new(big.Rat).Abs(x)
	case subNumerator:
		v, _ := roundHalfUp(d.Mul(x, new(big.Rat).SetInt64(sub.denominator())))
		return d.SetInt64(v)
	case subSame:
	}
	return x
}

func (sub *substitution) formatInt(n int64, t *textBuf, pos, depth int) error {
	switch {
	case sub.ruleToUse != nil:
		return sub.ruleToUse.formatInt(sub.transformInt(n), t, pos+sub.pos, depth)
	case sub.set != nil:
		return sub.set.formatInt(sub.transformInt(n), t, pos+sub.pos, depth)
	}
	t.insert(pos+sub.pos, sub.format.format(sub.transformRat(new(big.Rat).SetInt64(n)), t.env.sym))
	return nil
}

func (sub *substitution) formatRat(x *big.Rat, t *textBuf, pos, depth int) error {
	switch {
	case sub.ruleToUse != nil:
		return sub.ruleToUse.formatRat(sub.transformRat(x), t, pos+sub.pos, depth)
	case sub.byDigits:
		digits := fractionDigits(x)
		for i := len(digits) - 1; i >= 0; i-- {
			if i < len(digits)-1 && sub.useSpaces {
				t.insert(pos+sub.pos, " ")
			}
			if err := sub.set.formatInt(int64(digits[i]-'0'), t, pos+sub.pos, depth); err != nil {
				return err
			}
		}
		return nil
	}
	v := sub.transformRat(x)
	if sub.kind == subNumerator && sub.withZeros && sub.set != nil {
		nf, _ := truncate(v)
		before := len(t.b)
		for nf *= 10; nf < sub.denominator(); nf *= 10 {
			t.insert(pos+sub.pos, " ")
			if err := sub.set.formatInt(0, t, pos+sub.pos, depth); err != nil {
				return err
			}
		}
		pos += len(t.b) - before
	}
	switch {
	case sub.set != nil && v.IsInt():
		n, ok := truncate(v)
		if !ok {
			return errNoRule
		}
		return sub.set.formatInt(n, t, pos+sub.pos, depth)
	case sub.set != nil:
		return sub.set.formatRat(v, t, pos+sub.pos, depth)
	}
	t.insert(pos+sub.pos, sub.format.format(v, t.env.sym))
	return nil
}

var ratOne = big.NewRat(1, 1)

func floorRat(x *big.Rat) *big.Rat {
	q := new(big.Int).Div(x.Num(), x.Denom())
	return new(big.Rat).SetInt(q)
}

// truncRat is the integer part toward zero. ICU4J 78.3 takes Math.floor, which reaches a negative number only in a rule
// set without a -x rule, where it writes -7.75 as minus eight point seven five; toward zero it is minus seven.
func truncRat(x *big.Rat) *big.Rat {
	return new(big.Rat).SetInt(new(big.Int).Quo(x.Num(), x.Denom()))
}

func int64Of(i *big.Int) (int64, bool) {
	if !i.IsInt64() {
		return 0, false
	}
	return i.Int64(), true
}

// roundHalfUp rounds as Math.round of ICU4J 78.3 NFRuleSet does (Java 25): floor(x + 1/2).
func roundHalfUp(x *big.Rat) (int64, bool) {
	h := new(big.Rat).Add(x, big.NewRat(1, 2))
	return int64Of(new(big.Int).Div(h.Num(), h.Denom()))
}

func truncate(x *big.Rat) (int64, bool) {
	return int64Of(new(big.Int).Quo(x.Num(), x.Denom()))
}

func fractionDigits(x *big.Rat) string {
	f := new(big.Rat).Abs(x)
	f.Sub(f, floorRat(f))
	if f.Sign() == 0 {
		return ""
	}
	places, _ := terminating(f.Denom())
	n := new(big.Int).Mul(f.Num(), pow10(places))
	n.Quo(n, f.Denom())
	s := n.String()
	s = strings.Repeat("0", places-len(s)) + s
	return strings.TrimRight(s, "0")
}
