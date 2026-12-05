package ops

import (
	"fmt"
	"maps"
	"math/big"
	"strconv"
	"strings"
	"sync"

	"github.com/ZhijieGears/quantity/gen"
)

type UnitRow struct {
	ID, Base, Factor, Offset string
	Prefix, Approximate      bool
	Special                  bool
}

type simpleUnit struct {
	factor  *big.Rat
	offset  *big.Rat
	dims    map[string]int
	approx  bool
	special bool
}

type Units struct {
	simple   map[string]*simpleUnit
	prefixes map[string]*big.Rat
	longest  int
	mu       sync.RWMutex
	cache    map[string]*Compound
}

const cacheSize = 4096

func NewUnits(rows []UnitRow) (*Units, error) {
	u := &Units{simple: map[string]*simpleUnit{}, prefixes: map[string]*big.Rat{}, cache: map[string]*Compound{}}
	bases := map[string]string{}
	for _, r := range rows {
		f, ok := new(big.Rat).SetString(r.Factor)
		if !ok {
			return nil, fmt.Errorf("unit %s: factor %q", r.ID, r.Factor)
		}
		if r.Prefix {
			u.prefixes[r.ID] = f
			continue
		}
		s := &simpleUnit{factor: f, approx: r.Approximate, special: r.Special}
		if r.Offset != "" {
			if s.offset, ok = new(big.Rat).SetString(r.Offset); !ok {
				return nil, fmt.Errorf("unit %s: offset %q", r.ID, r.Offset)
			}
		}
		if r.Base == r.ID {
			s.dims = map[string]int{r.ID: 1}
		}
		u.simple[r.ID] = s
		bases[r.ID] = r.Base
		u.longest = max(u.longest, strings.Count(r.ID, "-")+1)
	}
	for id, base := range bases {
		if u.simple[id].dims != nil {
			continue
		}
		c, p := u.parse(base)
		if p != "" || c.factor.Cmp(big.NewRat(1, 1)) != 0 {
			return nil, fmt.Errorf("unit %s: base unit %s is not a product of base units", id, base)
		}
		u.simple[id].dims = c.dims
	}
	return u, nil
}

type Compound struct {
	factor  *big.Rat
	offset  *big.Rat
	dims    map[string]int
	approx  bool
	special bool
}

var powers = func() map[string]int {
	m := map[string]int{"square": 2, "cubic": 3}
	for n := 2; n <= 15; n++ {
		m["pow"+strconv.Itoa(n)] = n
	}
	return m
}()

// Unit resolves a unit identifier of UTS #35 part 6 section 3: components joined by "-", each an optional power
// (square, cubic, pow2 to pow15), an optional SI or binary prefix and a simple unit, or a number; "per" once,
// before the components of the denominator.
func (u *Units) Unit(id string) (*Compound, gen.ValueProblem) {
	u.mu.RLock()
	c, ok := u.cache[id]
	u.mu.RUnlock()
	if ok {
		return c, ""
	}
	c, p := u.parse(id)
	if p != "" {
		return nil, p
	}
	u.mu.Lock()
	if len(u.cache) < cacheSize {
		u.cache[id] = c
	}
	u.mu.Unlock()
	return c, ""
}

func (u *Units) parse(id string) (*Compound, gen.ValueProblem) {
	c := &Compound{factor: big.NewRat(1, 1), dims: map[string]int{}}
	tokens := strings.Split(id, "-")
	sign, components := 1, 0
	var single *simpleUnit
	for i := 0; i < len(tokens); {
		if tokens[i] == "per" && sign == 1 {
			sign = -1
			i++
			continue
		}
		power := 1
		if n, ok := powers[tokens[i]]; ok {
			power = n
			i++
		}
		if i == len(tokens) {
			return nil, ProblemUnknownUnit
		}
		components++
		if n, ok := unitConstant(tokens[i]); ok {
			mulPow(c.factor, n, sign*power)
			i++
			continue
		}
		s, prefix, n := u.simpleAt(tokens[i:])
		if s == nil {
			return nil, ProblemUnknownUnit
		}
		i += n
		f := new(big.Rat).Set(s.factor)
		if prefix != nil {
			f.Mul(f, prefix)
		}
		mulPow(c.factor, f, sign*power)
		for d, e := range s.dims {
			c.dims[d] += sign * power * e
			if c.dims[d] == 0 {
				delete(c.dims, d)
			}
		}
		c.approx = c.approx || s.approx
		c.special = c.special || s.special
		if sign == 1 && power == 1 && prefix == nil {
			single = s
		}
	}
	if components == 0 {
		return nil, ProblemUnknownUnit
	}
	if components == 1 && single != nil && single.offset != nil {
		c.offset = single.offset
	}
	return c, ""
}

func unitConstant(t string) (*big.Rat, bool) {
	if t == "" || t[0] < '1' || t[0] > '9' {
		return nil, false
	}
	if mant, exp, ok := strings.Cut(t, "e"); ok {
		if !digits(mant) || !digits(exp) || exp == "" {
			return nil, false
		}
	} else if !digits(t) {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(strings.Replace(t, "e", "E", 1))
	return r, ok
}

func (u *Units) simpleAt(tokens []string) (*simpleUnit, *big.Rat, int) {
	for n := min(len(tokens), u.longest); n > 0; n-- {
		name := strings.Join(tokens[:n], "-")
		if s, ok := u.simple[name]; ok {
			return s, nil, n
		}
		for p, f := range u.prefixes {
			if rest, ok := strings.CutPrefix(name, p); ok {
				if s, ok := u.simple[rest]; ok {
					return s, f, n
				}
			}
		}
	}
	return nil, nil, 0
}

func mulPow(r, f *big.Rat, n int) {
	for ; n > 0; n-- {
		r.Mul(r, f)
	}
	for ; n < 0; n++ {
		r.Quo(r, f)
	}
}

func sameDims(a, b map[string]int) bool { return maps.Equal(a, b) }

func inverseDims(a, b map[string]int) bool {
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	for d, e := range a {
		if b[d] != -e {
			return false
		}
	}
	return true
}

type Quantity struct {
	value  *big.Rat
	dims   map[string]int
	approx bool
}

func toBase(v *big.Rat, c *Compound) Quantity {
	b := new(big.Rat).Mul(v, c.factor)
	if c.offset != nil {
		b.Add(b, c.offset)
	}
	return Quantity{value: b, dims: c.dims, approx: c.approx}
}

// in writes the quantity in the unit; a unit of the inverse dimension takes the reciprocal (liter-per-100-kilometer
// to mile-per-gallon), as UnitsConverter of ICU4J 78.3 does.
func (q Quantity) in(c *Compound) (*big.Rat, gen.ValueProblem) {
	switch {
	case sameDims(q.dims, c.dims):
		r := new(big.Rat).Set(q.value)
		if c.offset != nil {
			r.Sub(r, c.offset)
		}
		return r.Quo(r, c.factor), ""
	case inverseDims(q.dims, c.dims) && c.offset == nil:
		if q.value.Sign() == 0 {
			return nil, ProblemDivisionByZero
		}
		r := new(big.Rat).Mul(q.value, c.factor)
		return r.Inv(r), ""
	}
	return nil, ProblemIncompatibleUnits
}

func decimalRat(d *Decimal) *big.Rat {
	r := new(big.Rat).SetInt(&d.coef)
	if d.exp >= 0 {
		return r.Mul(r, new(big.Rat).SetInt(pow10(d.exp)))
	}
	return r.Quo(r, new(big.Rat).SetInt(pow10(-d.exp)))
}

// Precision says how a rational result is written: at places, at significant digits, or exactly when its decimal
// expansion ends and else at 34 significant digits (the precision of IEEE 754 decimal128).
type Precision struct {
	Places      *int
	Significant int
	Mode        gen.RoundingMode
}

const defaultSignificant = 34

func (p Precision) write(r *big.Rat) (string, bool) {
	switch {
	case p.Places != nil:
		d := ratAt(r, -*p.Places, p.Mode)
		return d.String(), new(big.Rat).Sub(decimalRat(&d), r).Sign() == 0
	case p.Significant > 0:
		d := ratSignificant(r, p.Significant, p.Mode)
		return d.String(), new(big.Rat).Sub(decimalRat(&d), r).Sign() == 0
	}
	if places, ok := terminating(r.Denom()); ok {
		d := ratAt(r, -places, p.Mode)
		return d.String(), true
	}
	d := ratSignificant(r, defaultSignificant, p.Mode)
	return d.String(), false
}

func terminating(q *big.Int) (int, bool) {
	twos := int(q.TrailingZeroBits())
	x := new(big.Int).Rsh(q, uint(twos))
	fives := 0
	var quo, rem big.Int
	for x.Cmp(bigOne) > 0 {
		quo.QuoRem(x, bigFive, &rem)
		if rem.Sign() != 0 {
			return 0, false
		}
		x.Set(&quo)
		fives++
	}
	return max(twos, fives), true
}

var bigFive = big.NewInt(5)

func ratAt(r *big.Rat, exp int, mode gen.RoundingMode) Decimal {
	var d Decimal
	d.exp = exp
	n := new(big.Int).Set(r.Num())
	den := new(big.Int).Set(r.Denom())
	if exp < 0 {
		n.Mul(n, pow10(-exp))
	} else {
		den.Mul(den, pow10(exp))
	}
	d.coef.Set(divRound(n, den, mode))
	return d
}

func ratSignificant(r *big.Rat, sig int, mode gen.RoundingMode) Decimal {
	if r.Sign() == 0 {
		return Decimal{}
	}
	num := new(big.Int).Abs(r.Num())
	e := len(absDigits(num)) - len(absDigits(r.Denom()))
	lhs, rhs := new(big.Int).Set(num), new(big.Int).Set(r.Denom())
	if e >= 0 {
		rhs.Mul(rhs, pow10(e))
	} else {
		lhs.Mul(lhs, pow10(-e))
	}
	if lhs.Cmp(rhs) < 0 {
		e--
	}
	d := ratAt(r, e-sig+1, mode)
	if len(absDigits(&d.coef)) > sig {
		d.coef.Quo(&d.coef, bigTen)
		d.exp++
	}
	return d
}

func quantityProblem(p gen.ValueProblem) gen.QuantityResult {
	return gen.QuantityResult{Problem: gen.NewOptValueProblem(p)}
}

func (u *Units) result(q Quantity, to *Compound, p Precision) gen.QuantityResult {
	v, problem := q.in(to)
	if problem != "" {
		return quantityProblem(problem)
	}
	s, exact := p.write(v)
	return gen.QuantityResult{Number: gen.NewOptString(s), Exact: gen.NewOptBool(exact && !q.approx && !to.approx)}
}

func (u *Units) Convert(to string, p Precision, v gen.UnitValue) gen.QuantityResult {
	d, problem := ParseDecimal(string(v.Number))
	if problem != "" {
		return quantityProblem(problem)
	}
	from, problem := u.Unit(v.Unit)
	if problem != "" {
		return quantityProblem(problem)
	}
	target, problem := u.Unit(to)
	if problem != "" {
		return quantityProblem(problem)
	}
	if from.special || target.special {
		return quantityProblem(ProblemUnsupportedUnit)
	}
	return u.result(toBase(decimalRat(&d), from), target, p)
}
