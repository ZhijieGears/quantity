package main

import (
	"maps"
	"math/big"
	"regexp"
	"strings"
)

var calcToken = regexp.MustCompile(`^\s*(?:([0-9.]+(?:[eE][-+]?[0-9]+)?)(?:\s+([a-z][a-z0-9-]*))?|([-+*/()]))`)

type calcError string

// calc evaluates an expression of contract paths./units/calculate by recursive descent: expr = term {(+|-) term},
// term = factor {(*|/) factor}, factor = - factor | ( expr ) | number [unit].
type calc struct {
	tokens [][]string
	pos    int
}

func (c *calc) peek() []string {
	if c.pos < len(c.tokens) {
		return c.tokens[c.pos]
	}
	return nil
}

func (c *calc) op(o string) bool {
	if t := c.peek(); t != nil && t[3] == o {
		c.pos++
		return true
	}
	return false
}

func (c *calc) expr() quantity {
	q := c.term()
	for {
		plus := c.op("+")
		if !plus && !c.op("-") {
			return q
		}
		r := c.term()
		if !maps.Equal(q.dims, r.dims) {
			panic(calcError("incompatible_units"))
		}
		if plus {
			q.v = new(big.Rat).Add(q.v, r.v)
		} else {
			q.v = new(big.Rat).Sub(q.v, r.v)
		}
		q.approx = q.approx || r.approx
	}
}

func (c *calc) term() quantity {
	q := c.factor()
	for {
		mul := c.op("*")
		if !mul && !c.op("/") {
			return q
		}
		r := c.factor()
		dims := maps.Clone(q.dims)
		sign := 1
		if mul {
			q.v = new(big.Rat).Mul(q.v, r.v)
		} else {
			if r.v.Sign() == 0 {
				panic(calcError("division_by_zero"))
			}
			q.v = new(big.Rat).Quo(q.v, r.v)
			sign = -1
		}
		for b, n := range r.dims {
			dims[b] += sign * n
			if dims[b] == 0 {
				delete(dims, b)
			}
		}
		q.dims, q.approx = dims, q.approx || r.approx
	}
}

func (c *calc) factor() quantity {
	if c.op("-") {
		if t := c.peek(); t != nil && t[1] != "" {
			return c.number("-")
		}
		q := c.factor()
		q.v = new(big.Rat).Neg(q.v)
		return q
	}
	if c.op("(") {
		q := c.expr()
		if !c.op(")") {
			panic(calcError("not_an_expression"))
		}
		return q
	}
	return c.number("")
}

// number reads a number and its unit; sign is the minus written before it, which a unit with an offset takes as
// part of the number (-20 celsius is 253.15 kelvin).
func (c *calc) number(sign string) quantity {
	t := c.peek()
	if t == nil || t[1] == "" {
		panic(calcError("not_an_expression"))
	}
	c.pos++
	x, prob := parseDec(sign + t[1])
	if prob != "" {
		panic(calcError(prob))
	}
	q := quantity{v: x.r, dims: map[string]int{}}
	if t[2] != "" {
		u, prob := parseUnit(t[2])
		if prob != "" {
			panic(calcError(prob))
		}
		if u.special {
			panic(calcError("unsupported_unit"))
		}
		if u.offset != nil {
			if len(c.tokens) > 1+boolInt(c.tokens[0][3] == "-") {
				panic(calcError("offset_unit"))
			}
			q.offsets = true
		}
		q.v = new(big.Rat).Mul(q.v, u.factor)
		if u.offset != nil {
			q.v.Add(q.v, u.offset)
		}
		q.dims, q.approx = u.dims, u.approx
	}
	return q
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// opCalculate: contract paths./units/calculate.
func opCalculate(p obj, v any) (out obj) {
	text := v.(string)
	c := &calc{}
	for rest := text; strings.TrimSpace(rest) != ""; {
		m := calcToken.FindStringSubmatch(rest)
		if m == nil {
			return problem("not_an_expression")
		}
		c.tokens = append(c.tokens, m)
		rest = rest[len(m[0]):]
	}
	to := compound{factor: big.NewRat(1, 1), dims: map[string]int{}}
	if id := str(p, "to"); id != "" {
		var prob string
		if to, prob = parseUnit(id); prob != "" {
			return problem(prob)
		}
	}
	defer func() {
		switch e := recover().(type) {
		case nil:
		case calcError:
			out = problem(string(e))
		default:
			panic(e)
		}
	}()
	q := c.expr()
	if c.pos != len(c.tokens) {
		return problem("not_an_expression")
	}
	return express(q, to, p)
}
