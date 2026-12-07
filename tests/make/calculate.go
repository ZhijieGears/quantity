package main

import (
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"

	"github.com/ZhijieGears/quantity/internal/casejson"
)

// node is a parsed expression of calculateQuantities (contract quantity 0.2.0): a number with an optional unit, a sign,
// or an operation.
type node struct {
	op          byte
	number      string
	unit        string
	left, right *node
}

var (
	numberToken = regexp.MustCompile(`^(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?`)
	unitToken   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(-[A-Za-z0-9]+)*`)
)

type parser struct {
	s   string
	pos int
}

func (p *parser) skip() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t') {
		p.pos++
	}
}

func (p *parser) peek() byte {
	p.skip()
	if p.pos < len(p.s) {
		return p.s[p.pos]
	}
	return 0
}

// expr := term (("+" | "-") term)*; term := unary (("*" | "/") unary)*; unary := ("+" | "-") unary | primary; primary
// := "(" expr ")" | number [unit] (contract quantity 0.2.0, calculateQuantities: numbers each with an optional unit,
// joined by + - * / and parentheses).
func (p *parser) expr() *node {
	n := p.term()
	for n != nil && (p.peek() == '+' || p.peek() == '-') {
		op := p.s[p.pos]
		p.pos++
		r := p.term()
		if r == nil {
			return nil
		}
		n = &node{op: op, left: n, right: r}
	}
	return n
}

func (p *parser) term() *node {
	n := p.unary()
	for n != nil && (p.peek() == '*' || p.peek() == '/') {
		op := p.s[p.pos]
		p.pos++
		r := p.unary()
		if r == nil {
			return nil
		}
		n = &node{op: op, left: n, right: r}
	}
	return n
}

func (p *parser) unary() *node {
	switch c := p.peek(); c {
	case '+', '-':
		p.pos++
		n := p.unary()
		if n == nil {
			return nil
		}
		return &node{op: 'u', number: string(c), left: n}
	case '(':
		p.pos++
		n := p.expr()
		if n == nil || p.peek() != ')' {
			return nil
		}
		p.pos++
		return n
	}
	m := numberToken.FindString(p.s[p.pos:])
	if m == "" {
		return nil
	}
	p.pos += len(m)
	n := &node{op: 'n', number: m}
	p.skip()
	if u := unitToken.FindString(p.s[p.pos:]); u != "" {
		p.pos += len(u)
		n.unit = u
	}
	return n
}

type quantity struct {
	value *big.Rat
	dims  map[string]int
}

func literals(n *node, out []*node) []*node {
	if n == nil {
		return out
	}
	if n.op == 'n' {
		return append(out, n)
	}
	return literals(n.right, literals(n.left, out))
}

func evaluate(n *node, unitsOf map[*node]unitValue) (quantity, string) {
	switch n.op {
	case 'n':
		d, _ := parseDecimal(n.number)
		u := unitsOf[n]
		return quantity{new(big.Rat).Mul(d.value, u.factor), u.dims}, ""
	case 'u':
		q, p := evaluate(n.left, unitsOf)
		if p == "" && n.number == "-" {
			q.value = new(big.Rat).Neg(q.value)
		}
		return q, p
	}
	a, p := evaluate(n.left, unitsOf)
	if p != "" {
		return a, p
	}
	b, p := evaluate(n.right, unitsOf)
	if p != "" {
		return b, p
	}
	switch n.op {
	case '+', '-':
		if !sameDims(a.dims, b.dims, 1) {
			return a, "incompatible_units"
		}
		if n.op == '+' {
			return quantity{new(big.Rat).Add(a.value, b.value), a.dims}, ""
		}
		return quantity{new(big.Rat).Sub(a.value, b.value), a.dims}, ""
	}
	dims := map[string]int{}
	sign := 1
	if n.op == '/' {
		if b.value.Sign() == 0 {
			return a, "division_by_zero"
		}
		sign = -1
	}
	for k, v := range a.dims {
		dims[k] += v
	}
	for k, v := range b.dims {
		dims[k] += sign * v
		if dims[k] == 0 {
			delete(dims, k)
		}
	}
	if n.op == '*' {
		return quantity{new(big.Rat).Mul(a.value, b.value), dims}, ""
	}
	return quantity{new(big.Rat).Quo(a.value, b.value), dims}, ""
}

// opCalculate is calculateQuantities of contract/openapi.yaml (quantity 0.2.0). The problems come in the order the
// expression is read: its syntax (not_an_expression), its numbers, its units, a unit with an offset among several
// numbers (offset_unit), the arithmetic (incompatible_units, division_by_zero), then the unit to. A single number keeps
// its unit's offset, so "-20 celsius" is a temperature; without to the result must have no dimension.
func opCalculate(params obj, value any) obj {
	p := &parser{s: asText(value)}
	tree := p.expr()
	if tree == nil || p.peek() != 0 {
		return problem("not_an_expression")
	}
	lits := literals(tree, nil)
	unitsOf := map[*node]unitValue{}
	approximate := false
	for _, l := range lits {
		if _, pr := parseDecimal(l.number); pr != "" {
			return problem(pr)
		}
		u := unitValue{factor: big.NewRat(1, 1), offset: new(big.Rat), dims: map[string]int{}}
		if l.unit != "" {
			var pr string
			if u, pr = parseUnit(l.unit); pr != "" {
				return problem(pr)
			}
		}
		unitsOf[l] = u
		approximate = approximate || u.approximate
	}
	var q quantity
	if len(lits) == 1 {
		var pr string
		if q, pr = evaluate(tree, unitsOf); pr != "" {
			return problem(pr)
		}
		q.value.Add(q.value, unitsOf[lits[0]].offset)
	} else {
		for _, l := range lits {
			if unitsOf[l].offset.Sign() != 0 {
				return problem("offset_unit")
			}
		}
		var pr string
		if q, pr = evaluate(tree, unitsOf); pr != "" {
			return problem(pr)
		}
	}
	result := q.value
	if to := str(params, "to"); to != "" {
		u, pr := parseUnit(to)
		if pr != "" {
			return problem(pr)
		}
		approximate = approximate || u.approximate
		if result, pr = convert(q.value, q.dims, u); pr != "" {
			return problem(pr)
		}
	} else if len(q.dims) != 0 {
		return problem("incompatible_units")
	}
	number, exact := roundWritten(result, params)
	return obj{"number": number, "exact": exact && !approximate}
}

// pintDifferences are the cases (value, then to) where Pint 0.26.2 (tests/sources) answers differently from the
// contract for a reason outside the arithmetic, with the reference's answer: a problem, or "" for a number the check
// skips.
var pintDifferences = map[[2]string]string{
	// Pint 0.26.2 has no Beaufort scale and calls it an unknown unit; the contract makes CLDR's scale unit
	// unsupported_unit.
	{"1 beaufort", "meter-per-second"}: "unsupported_unit",
	// Pint 0.26.2's parsec is 1 au / tan(1″); CLDR's, as IAU resolution B2 (2015) defines it, 648000/π au, 8e-12 apart.
	{"1 meter", "parsec"}: "",
}

// checkPint compares the reference with Pint 0.26.2's exact results (tests/sources/pint-calculate-quantities.json,
// launchpad docs/platform/gears.md 2.4, differential check): an exact result must be Pint's value; a rounded one must
// be Pint's value written the same way, or within 1e-15 of it where CLDR's approximate π differs from Pint's.
func checkPint(results []obj, values []any) error {
	b, err := os.ReadFile(filepath.Join("tests", "sources", "pint-calculate-quantities.json"))
	if err != nil {
		return err
	}
	var pint struct {
		Reference struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Runtime string `json:"runtime"`
		} `json:"reference"`
		Cases []struct {
			Value   string `json:"value"`
			Params  obj    `json:"params"`
			Number  string `json:"number"`
			Problem string `json:"problem"`
		} `json:"cases"`
	}
	if err := casejson.Decode(b, &pint); err != nil {
		return err
	}
	if r := pint.Reference; r.Name != "pint" || r.Version == "" || r.Runtime == "" {
		return fmt.Errorf("pint: the header names %q %q %q, not pint with its version and runtime", r.Name, r.Version, r.Runtime)
	}
	if len(pint.Cases) != len(results) {
		return fmt.Errorf("pint: %d cases, the inputs have %d", len(pint.Cases), len(results))
	}
	used := map[[2]string]bool{}
	for i, c := range pint.Cases {
		res := results[i]
		if c.Value != values[i] {
			return fmt.Errorf("pint case %d is %q, the input is %v", i, c.Value, values[i])
		}
		key := [2]string{c.Value, str(c.Params, "to")}
		want, differs := pintDifferences[key]
		if differs {
			if used[key] {
				return fmt.Errorf("pint: %q to %q is listed as a difference but appears twice", c.Value, key[1])
			}
			used[key] = true
		}
		if differs && want == "" {
			continue
		}
		if differs && c.Problem == want {
			return fmt.Errorf("pint: %q is listed as a difference but pint now gives the same %s", c.Value, want)
		}
		if c.Problem != "" {
			if !differs {
				want = c.Problem
			}
			if res["problem"] != want {
				return fmt.Errorf("pint: %q gives %s, the reference %v", c.Value, want, res)
			}
			continue
		}
		pv, ok := new(big.Rat).SetString(c.Number)
		number, _ := res["number"].(string)
		mine, ok2 := new(big.Rat).SetString(number)
		if !ok || !ok2 {
			return fmt.Errorf("pint: %q gives %s, the reference %v", c.Value, c.Number, res)
		}
		if res["exact"] == true {
			if mine.Cmp(pv) != 0 {
				return fmt.Errorf("pint: %q is exactly %s, the reference %s", c.Value, c.Number, number)
			}
			continue
		}
		written, _ := roundWritten(pv, c.Params)
		diff := new(big.Rat).Abs(new(big.Rat).Sub(mine, pv))
		if written != number && diff.Cmp(new(big.Rat).Mul(new(big.Rat).Abs(pv), big.NewRat(1, 1_000_000_000_000_000))) > 0 {
			return fmt.Errorf("pint: %q is %s (written %s), the reference %s", c.Value, c.Number, written, number)
		}
	}
	for key := range pintDifferences {
		if !used[key] {
			return fmt.Errorf("pint: the difference %q to %q matches no case", key[0], key[1])
		}
	}
	return nil
}
