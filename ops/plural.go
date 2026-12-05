package ops

import (
	"fmt"
	"strconv"
	"strings"
)

// pluralRules are the plural rules of CLDR (UTS #35 part 3 section 5) for one locale, evaluated on integers only:
// the rule-based number formats choose plural forms for whole numbers.
type pluralRules struct {
	cardinal, ordinal []pluralRule
}

type pluralRule struct {
	key string
	or  [][]relation
}

type relation struct {
	operand byte
	mod     int64
	not     bool
	ranges  [][2]int64
}

func parsePluralRules(text string) ([]pluralRule, error) {
	var rules []pluralRule
	for line := range strings.SplitSeq(text, "\n") {
		key, cond, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		r := pluralRule{key: strings.TrimSpace(key)}
		cond = strings.TrimSpace(cond)
		if cond != "" {
			for and := range strings.SplitSeq(cond, " or ") {
				var rels []relation
				for rel := range strings.SplitSeq(and, " and ") {
					x, err := parseRelation(strings.TrimSpace(rel))
					if err != nil {
						return nil, fmt.Errorf("%s: %w", key, err)
					}
					rels = append(rels, x)
				}
				r.or = append(r.or, rels)
			}
		}
		rules = append(rules, r)
	}
	return rules, nil
}

func parseRelation(s string) (relation, error) {
	var r relation
	op, list, ok := strings.Cut(s, "!=")
	if ok {
		r.not = true
	} else if op, list, ok = strings.Cut(s, "="); !ok {
		return r, fmt.Errorf("bad relation %q", s)
	}
	op = strings.TrimSpace(op)
	if expr, mod, ok := strings.Cut(op, "%"); ok {
		m, err := strconv.ParseInt(strings.TrimSpace(mod), 10, 64)
		if err != nil {
			return r, fmt.Errorf("bad modulus in %q", s)
		}
		op, r.mod = strings.TrimSpace(expr), m
	}
	if len(op) != 1 || !strings.Contains("nivwftce", op) {
		return r, fmt.Errorf("bad operand in %q", s)
	}
	r.operand = op[0]
	for item := range strings.SplitSeq(list, ",") {
		lo, hi, isRange := strings.Cut(strings.TrimSpace(item), "..")
		a, err := strconv.ParseInt(lo, 10, 64)
		if err != nil {
			return r, fmt.Errorf("bad value in %q", s)
		}
		b := a
		if isRange {
			if b, err = strconv.ParseInt(hi, 10, 64); err != nil {
				return r, fmt.Errorf("bad range in %q", s)
			}
		}
		r.ranges = append(r.ranges, [2]int64{a, b})
	}
	return r, nil
}

func (r relation) holds(n int64) bool {
	v := int64(0)
	if r.operand == 'n' || r.operand == 'i' {
		v = n
	}
	if r.mod != 0 {
		v %= r.mod
	}
	in := false
	for _, x := range r.ranges {
		if x[0] <= v && v <= x[1] {
			in = true
			break
		}
	}
	return in != r.not
}

func (p *pluralRules) selectFor(ordinal bool, n int64) string {
	if p == nil {
		return "other"
	}
	if n < 0 {
		n = -n
	}
	rules := p.cardinal
	if ordinal {
		rules = p.ordinal
	}
	for _, r := range rules {
		for _, and := range r.or {
			all := true
			for _, rel := range and {
				if !rel.holds(n) {
					all = false
					break
				}
			}
			if all {
				return r.key
			}
		}
	}
	return "other"
}
