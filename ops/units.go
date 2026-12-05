package ops

import (
	"fmt"
	"maps"
	"math/big"
	"strconv"
	"strings"
	"sync"

	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/quantity/gen"
)

type simpleUnit struct {
	factor  *big.Rat
	offset  *big.Rat
	dims    map[string]int
	approx  bool
	special bool
}

type Units struct {
	p        *datapack.Pack
	prefixes []string
	longest  int
	mu       sync.RWMutex
	simple   map[string]*simpleUnit
	prefix   map[string]*big.Rat
	cache    map[string]*Compound
}

const cacheSize = 4096

func NewUnits(p *datapack.Pack) (*Units, error) {
	u := &Units{p: p, simple: map[string]*simpleUnit{}, prefix: map[string]*big.Rat{}, cache: map[string]*Compound{}}
	var ids []string
	for r := range p.Rows() {
		id := p.Value(r, "id")
		if p.Value(r, "kind") == "prefix" {
			u.prefixes = append(u.prefixes, id)
			continue
		}
		ids = append(ids, id)
		u.longest = max(u.longest, strings.Count(id, "-")+1)
	}
	for _, id := range u.prefixes {
		if _, err := u.prefixFactor(id); err != nil {
			return nil, err
		}
	}
	for _, id := range ids {
		if _, err := u.build(id); err != nil {
			return nil, err
		}
	}
	clear(u.simple)
	clear(u.prefix)
	return u, nil
}

func (u *Units) row(id string) (int, bool) {
	var buf [1]int
	rows := u.p.Find("id", id, buf[:0])
	if len(rows) == 0 {
		return 0, false
	}
	return rows[0], true
}

func (u *Units) prefixFactor(id string) (*big.Rat, error) {
	u.mu.RLock()
	f, ok := u.prefix[id]
	u.mu.RUnlock()
	if ok {
		return f, nil
	}
	r, _ := u.row(id)
	f, ok = new(big.Rat).SetString(u.p.Value(r, "factor"))
	if !ok {
		return nil, fmt.Errorf("prefix %s: factor %q", id, u.p.Value(r, "factor"))
	}
	u.mu.Lock()
	u.prefix[id] = f
	u.mu.Unlock()
	return f, nil
}

func (u *Units) unit(id string) *simpleUnit {
	u.mu.RLock()
	s, ok := u.simple[id]
	u.mu.RUnlock()
	if ok {
		return s
	}
	s, _ = u.build(id)
	return s
}

func (u *Units) build(id string) (*simpleUnit, error) {
	r, ok := u.row(id)
	if !ok || u.p.Value(r, "kind") == "prefix" {
		return nil, nil
	}
	factor, offset := u.p.Value(r, "factor"), u.p.Value(r, "offset")
	s := &simpleUnit{approx: u.p.Value(r, "approximate") != "", special: u.p.Value(r, "special") != ""}
	if s.factor, ok = new(big.Rat).SetString(factor); !ok {
		return nil, fmt.Errorf("unit %s: factor %q", id, factor)
	}
	if offset != "" {
		if s.offset, ok = new(big.Rat).SetString(offset); !ok {
			return nil, fmt.Errorf("unit %s: offset %q", id, offset)
		}
	}
	if base := u.p.Value(r, "base"); base == id {
		s.dims = map[string]int{id: 1}
	} else {
		c, p := u.parse(base)
		if p != "" || c.factor.Cmp(big.NewRat(1, 1)) != 0 {
			return nil, fmt.Errorf("unit %s: base unit %s is not a product of base units", id, base)
		}
		s.dims = c.dims
	}
	u.mu.Lock()
	u.simple[id] = s
	u.mu.Unlock()
	return s, nil
}

type Compound struct {
	factor  *big.Rat
	offset  *big.Rat
	dims    map[string]int
	approx  bool
	special bool
}

// unitPower reads a power of UTS #35 part 6 section 3: square, cubic, pow2 to pow15.
func unitPower(s string) (int, bool) {
	switch s {
	case "square":
		return 2, true
	case "cubic":
		return 3, true
	}
	n, ok := strings.CutPrefix(s, "pow")
	if !ok {
		return 0, false
	}
	v, err := strconv.Atoi(n)
	return v, err == nil && v >= 2 && v <= 15 && strconv.Itoa(v) == n
}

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
		if n, ok := unitPower(tokens[i]); ok {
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
		if s := u.unit(name); s != nil {
			return s, nil, n
		}
		for _, p := range u.prefixes {
			if rest, ok := strings.CutPrefix(name, p); ok {
				if s := u.unit(rest); s != nil {
					f, _ := u.prefixFactor(p)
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
	if d.exp >= 0 {
		n := new(big.Int).Mul(&d.coef, pow10(d.exp))
		return new(big.Rat).SetInt(n)
	}
	return new(big.Rat).SetFrac(new(big.Int).Set(&d.coef), pow10(-d.exp))
}

func scaled(d *Decimal, from, to *big.Rat) *big.Rat {
	num := new(big.Int).Mul(&d.coef, from.Num())
	num.Mul(num, to.Denom())
	den := new(big.Int).Mul(from.Denom(), to.Num())
	if d.exp >= 0 {
		num.Mul(num, pow10(d.exp))
	} else {
		den.Mul(den, pow10(-d.exp))
	}
	return new(big.Rat).SetFrac(num, den)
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
		d, exact := ratAt(r, -*p.Places, p.Mode)
		return d.String(), exact
	case p.Significant > 0:
		d, exact := ratSignificant(r, p.Significant, p.Mode)
		return d.String(), exact
	}
	if places, ok := terminating(r.Denom()); ok {
		d, _ := ratAt(r, -places, p.Mode)
		return d.String(), true
	}
	d, _ := ratSignificant(r, defaultSignificant, p.Mode)
	return d.String(), false
}

func terminating(q *big.Int) (int, bool) {
	twos := int(q.TrailingZeroBits())
	x := new(big.Int).Rsh(q, uint(twos))
	fives := 0
	var quo, rem big.Int
	for c := bigs.get(); x.Cmp(c.one) > 0; {
		quo.QuoRem(x, c.five, &rem)
		if rem.Sign() != 0 {
			return 0, false
		}
		x.Set(&quo)
		fives++
	}
	return max(twos, fives), true
}

func ratAt(r *big.Rat, exp int, mode gen.RoundingMode) (Decimal, bool) {
	var d Decimal
	d.exp = exp
	n, den := r.Num(), r.Denom()
	if exp < 0 {
		n = new(big.Int).Mul(n, pow10(-exp))
	} else if exp > 0 {
		den = new(big.Int).Mul(den, pow10(exp))
	}
	exact := divRoundInto(&d.coef, n, den, mode)
	return d, exact
}

func decimalDigits(x *big.Int) int {
	n := int(float64(x.BitLen()-1)*0.30102999) + 1
	for x.CmpAbs(pow10(n)) >= 0 {
		n++
	}
	return n
}

func ratSignificant(r *big.Rat, sig int, mode gen.RoundingMode) (Decimal, bool) {
	if r.Sign() == 0 {
		return Decimal{}, true
	}
	num, den := r.Num(), r.Denom()
	e := decimalDigits(num) - decimalDigits(den)
	var lhs, rhs big.Int
	if e >= 0 {
		lhs.Abs(num)
		rhs.Mul(den, pow10(e))
	} else {
		lhs.Mul(num, pow10(-e))
		lhs.Abs(&lhs)
		rhs.Set(den)
	}
	if lhs.Cmp(&rhs) < 0 {
		e--
	}
	d, exact := ratAt(r, e-sig+1, mode)
	if d.coef.CmpAbs(pow10(sig)) >= 0 {
		d.coef.Quo(&d.coef, bigs.get().ten)
		d.exp++
	}
	return d, exact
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
	if from.offset == nil && target.offset == nil && sameDims(from.dims, target.dims) {
		s, exact := p.write(scaled(&d, from.factor, target.factor))
		return gen.QuantityResult{Number: gen.NewOptString(s), Exact: gen.NewOptBool(exact && !from.approx && !target.approx)}
	}
	return u.result(toBase(decimalRat(&d), from), target, p)
}
