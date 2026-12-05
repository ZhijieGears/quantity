package ops

import (
	"math"
	"math/big"
	"strings"
)

// Parsing follows the strict (not lenient) parse of ICU4J 78.3 RuleBasedNumberFormat: every rule tries to match the
// text and the longest match wins. The values are exact rationals where ICU uses doubles.

type parsed struct {
	v *big.Rat
	n int
}

var ratZero = new(big.Rat)

func (s *ruleSet) parse(text string, upper float64, mask, depth int, e *env) parsed {
	best := parsed{v: ratZero}
	if depth >= recursionLimit || text == "" {
		return best
	}
	for i := range s.nonNumerical {
		r := s.nonNumericalFor(i, e)
		if r == nil || mask>>i&1 != 0 {
			continue
		}
		mask |= 1 << i
		if i == infinityIndex || i == nanIndex {
			continue
		}
		if p := r.parse(text, false, upper, mask, depth+1, e); p.n > best.n {
			best = p
		}
	}
	for i := len(s.rules) - 1; i >= 0 && best.n < len(text); i-- {
		if !s.fraction && float64(s.rules[i].base) >= upper {
			continue
		}
		if p := s.rules[i].parse(text, s.fraction, upper, mask, depth+1, e); p.n > best.n {
			best = p
		}
	}
	return best
}

func (r *rbnfRule) subPos(sub *substitution) int {
	if sub == nil {
		return len(r.text)
	}
	return sub.pos
}

func (r *rbnfRule) parse(text string, fractionRule bool, upper float64, mask, depth int, e *env) parsed {
	sub1Pos, sub2Pos := r.subPos(r.sub1), r.subPos(r.sub2)
	work := text
	if prefix := r.text[:sub1Pos]; prefix != "" && strings.HasPrefix(text, prefix) {
		work = text[len(prefix):]
	}
	prefixLength := len(text) - len(work)
	if prefixLength == 0 && sub1Pos != 0 {
		return parsed{v: ratZero}
	}
	best := parsed{v: ratZero}
	base := new(big.Rat).SetInt64(max(0, r.base))
	p1 := r.matchToDelimiter(work, 0, base, r.text[sub1Pos:sub2Pos], r.sub1, upper, mask, depth, e)
	if p1.n != 0 || r.sub1 == nil {
		p2 := r.matchToDelimiter(work[p1.n:], 0, p1.v, r.text[sub2Pos:], r.sub2, upper, mask, depth, e)
		if (p2.n != 0 || r.sub2 == nil) && prefixLength+p1.n+p2.n > best.n {
			best = parsed{v: p2.v, n: prefixLength + p1.n + p2.n}
		}
	}
	if fractionRule && best.n > 0 && r.sub1 == nil && best.v.Sign() != 0 {
		best.v = new(big.Rat).Inv(best.v)
	}
	return best
}

func (r *rbnfRule) matchToDelimiter(text string, start int, base *big.Rat, delimiter string, sub *substitution,
	upper float64, mask, depth int, e *env,
) parsed {
	if delimiter == "" {
		if sub == nil {
			return parsed{v: base}
		}
		if p := sub.parse(text, base, upper, mask, depth, e); p.n != 0 {
			return p
		}
		return parsed{v: ratZero}
	}
	for dPos, dLen := r.findText(text, delimiter, start); dPos >= 0; dPos, dLen = r.findText(text, delimiter, dPos+dLen) {
		if dPos > 0 {
			if p := sub.parse(text[:dPos], base, upper, mask, depth, e); p.n == dPos {
				return parsed{v: p.v, n: dPos + dLen}
			}
		}
	}
	return parsed{v: ratZero}
}

func (r *rbnfRule) findText(text, key string, start int) (int, int) {
	if start > len(text) {
		return -1, 0
	}
	if r.plural == nil {
		i := strings.Index(text[start:], key)
		if i < 0 {
			return -1, 0
		}
		return start + i, len(key)
	}
	at, word := -1, -1
	for i, form := range r.plural.texts {
		j := strings.Index(text[start:], form)
		if j < 0 {
			continue
		}
		if j += start; j >= at && (word < 0 || len(form) > len(r.plural.texts[word])) {
			at, word = j, i
		}
	}
	if at < 0 {
		return -1, 0
	}
	ps := strings.Index(r.text, "$(")
	pe := ps + strings.Index(r.text[ps:], ")$") + 2
	prefix, suffix := r.text[:ps], r.text[pe:]
	match := len(r.plural.texts[word])
	if at-len(prefix) < 0 || !strings.HasPrefix(text[at-len(prefix):], prefix) ||
		!strings.HasPrefix(text[at+match:], suffix) {
		return -1, 0
	}
	return at - len(prefix), match + len(prefix) + len(suffix)
}

func (sub *substitution) upperBound(old float64) float64 {
	switch sub.kind {
	case subMultiplier, subModulus:
		return float64(sub.divisor())
	case subIntegral, subAbsolute:
		return math.MaxFloat64
	case subFractional:
		return 0
	case subNumerator:
		return float64(sub.denominator())
	case subSame:
	}
	return old
}

func (sub *substitution) compose(v, old *big.Rat) *big.Rat {
	switch sub.kind {
	case subMultiplier:
		return new(big.Rat).Mul(v, new(big.Rat).SetInt64(sub.divisor()))
	case subModulus:
		d := new(big.Rat).SetInt64(sub.divisor())
		q := new(big.Rat).Quo(old, d)
		t, _ := truncate(q)
		return q.Add(d.Mul(d, new(big.Rat).SetInt64(t)), v)
	case subIntegral, subFractional:
		return new(big.Rat).Add(v, old)
	case subAbsolute:
		return new(big.Rat).Neg(v)
	case subNumerator:
		if old.Sign() == 0 {
			return new(big.Rat)
		}
		return new(big.Rat).Quo(v, old)
	case subSame:
	}
	return v
}

func (sub *substitution) parse(text string, base *big.Rat, upper float64, mask, depth int, e *env) parsed {
	switch {
	case sub.ruleToUse != nil:
		p := sub.ruleToUse.parse(text, false, upper, mask, depth, e)
		if p.n != 0 {
			p.v = sub.compose(p.v, base)
		}
		return p
	case sub.byDigits:
		var digits []byte
		n := 0
		work := text
		for work != "" {
			p := sub.set.parse(work, 10, mask, depth, e)
			if p.n == 0 {
				break
			}
			d, _ := truncate(p.v)
			if d < 0 || d > 9 {
				break
			}
			digits = append(digits, "0123456789"[d])
			n += p.n
			work = work[p.n:]
			for strings.HasPrefix(work, " ") {
				work, n = work[1:], n+1
			}
		}
		v := new(big.Rat)
		if len(digits) > 0 {
			i, _ := new(big.Int).SetString(string(digits), 10)
			v.SetFrac(i, pow10(len(digits)))
		}
		return parsed{v: sub.compose(v, base), n: n}
	case sub.kind == subNumerator && sub.withZeros:
		zeros, n := 0, 0
		work := text
		for work != "" {
			p := sub.set.parse(work, 1, mask, depth, e)
			if p.n == 0 {
				break
			}
			zeros++
			n += p.n
			work = work[p.n:]
			for strings.HasPrefix(work, " ") {
				work, n = work[1:], n+1
			}
		}
		p := sub.parseIn(work, bigs.get().ratOne, sub.upperBound(upper), mask, depth, e)
		if p.n == 0 {
			return p
		}
		num, _ := truncate(p.v)
		d := int64(1)
		for d <= num {
			d *= 10
		}
		den := new(big.Int).Mul(big.NewInt(d), pow10(zeros))
		return parsed{v: new(big.Rat).SetFrac(big.NewInt(num), den), n: n + p.n}
	}
	upper = sub.upperBound(upper)
	return sub.parseIn(text, base, upper, mask, depth, e)
}

func (sub *substitution) parseIn(text string, base *big.Rat, upper float64, mask, depth int, e *env) parsed {
	var p parsed
	if sub.set != nil {
		p = sub.set.parse(text, upper, mask, depth, e)
	} else {
		p = sub.format.parse(text, e.sym)
	}
	if p.n == 0 {
		return parsed{v: ratZero}
	}
	p.v = sub.compose(p.v, base)
	return p
}
