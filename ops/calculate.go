package ops

import (
	"math/big"
	"strings"

	"github.com/ZhijieGears/quantity/gen"
)

type calculator struct {
	units      *Units
	src        string
	pos        int
	quantities int
	offset     bool
	err        gen.ValueProblem
}

func (c *calculator) fail(p gen.ValueProblem) Quantity {
	if c.err == "" {
		c.err = p
	}
	return Quantity{value: new(big.Rat), dims: map[string]int{}}
}

func (c *calculator) skip() {
	for c.pos < len(c.src) && (c.src[c.pos] == ' ' || c.src[c.pos] == '\t') {
		c.pos++
	}
}

func (c *calculator) peek() byte {
	c.skip()
	if c.pos < len(c.src) {
		return c.src[c.pos]
	}
	return 0
}

func (c *calculator) expr() Quantity {
	q := c.term()
	for c.err == "" {
		op := c.peek()
		if op != '+' && op != '-' {
			return q
		}
		c.pos++
		r := c.term()
		if !sameDims(q.dims, r.dims) {
			return c.fail(ProblemIncompatibleUnits)
		}
		v := new(big.Rat)
		if op == '+' {
			v.Add(q.value, r.value)
		} else {
			v.Sub(q.value, r.value)
		}
		q = Quantity{value: v, dims: q.dims, approx: q.approx || r.approx}
	}
	return q
}

func combine(a, b map[string]int, sign int) map[string]int {
	out := make(map[string]int, len(a)+len(b))
	for d, e := range a {
		out[d] = e
	}
	for d, e := range b {
		out[d] += sign * e
		if out[d] == 0 {
			delete(out, d)
		}
	}
	return out
}

func (c *calculator) term() Quantity {
	q := c.unary()
	for c.err == "" {
		op := c.peek()
		if op != '*' && op != '/' {
			return q
		}
		c.pos++
		r := c.unary()
		v := new(big.Rat)
		if op == '*' {
			q = Quantity{value: v.Mul(q.value, r.value), dims: combine(q.dims, r.dims, 1), approx: q.approx || r.approx}
			continue
		}
		if r.value.Sign() == 0 {
			return c.fail(ProblemDivisionByZero)
		}
		q = Quantity{value: v.Quo(q.value, r.value), dims: combine(q.dims, r.dims, -1), approx: q.approx || r.approx}
	}
	return q
}

func (c *calculator) unary() Quantity {
	if c.peek() == '-' {
		c.pos++
		if n := c.peek(); n >= '0' && n <= '9' || n == '.' {
			return c.primary(true)
		}
		q := c.unary()
		return Quantity{value: new(big.Rat).Neg(q.value), dims: q.dims, approx: q.approx}
	}
	return c.primary(false)
}

func (c *calculator) primary(neg bool) Quantity {
	if c.peek() == '(' {
		c.pos++
		q := c.expr()
		if c.peek() != ')' {
			return c.fail(ProblemNotAnExpression)
		}
		c.pos++
		return q
	}
	start := c.pos
	for c.pos < len(c.src) {
		b := c.src[c.pos]
		exponentSign := (b == '+' || b == '-') && c.pos > start && (c.src[c.pos-1] == 'e' || c.src[c.pos-1] == 'E')
		if strings.IndexByte("0123456789.eE", b) < 0 && !exponentSign {
			break
		}
		c.pos++
	}
	d, p := ParseDecimal(c.src[start:c.pos])
	if p != "" {
		return c.fail(ProblemNotAnExpression)
	}
	c.quantities++
	v := decimalRat(&d)
	if neg {
		v.Neg(v)
	}
	c.skip()
	start = c.pos
	for c.pos < len(c.src) && (c.src[c.pos] >= 'a' && c.src[c.pos] <= 'z' || c.src[c.pos] >= '0' && c.src[c.pos] <= '9' ||
		c.src[c.pos] == '-' && c.pos > start) {
		c.pos++
	}
	if c.pos == start {
		return Quantity{value: v, dims: map[string]int{}}
	}
	unit, p := c.units.Unit(c.src[start:c.pos])
	if p != "" {
		return c.fail(p)
	}
	if unit.special {
		return c.fail(ProblemUnsupportedUnit)
	}
	c.offset = c.offset || unit.offset != nil
	return toBase(v, unit)
}

func (u *Units) Calculate(to string, p Precision, expr string) gen.QuantityResult {
	target := &Compound{factor: big.NewRat(1, 1), dims: map[string]int{}}
	if to != "" {
		var problem gen.ValueProblem
		if target, problem = u.Unit(to); problem != "" {
			return quantityProblem(problem)
		}
		if target.special {
			return quantityProblem(ProblemUnsupportedUnit)
		}
	}
	c := &calculator{units: u, src: expr}
	q := c.expr()
	if c.err == "" && c.peek() != 0 {
		c.err = ProblemNotAnExpression
	}
	if c.err == "" && c.offset && c.quantities > 1 {
		c.err = ProblemOffsetUnit
	}
	if c.err != "" {
		return quantityProblem(c.err)
	}
	return u.result(q, target, p)
}
