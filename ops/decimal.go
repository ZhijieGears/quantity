package ops

import (
	"math/big"
	"strconv"
	"strings"

	"github.com/ZhijieGears/quantity/gen"
)

// Decimal is coef × 10^exp, exact.
type Decimal struct {
	coef big.Int
	exp  int
}

const maxExponent = 1000

type bigConstants struct {
	one, five, ten *big.Int
	powers         []*big.Int
	ratOne         *big.Rat
}

var bigs = once[bigConstants]{build: func() bigConstants {
	c := bigConstants{one: big.NewInt(1), five: big.NewInt(5), ten: big.NewInt(10), powers: make([]*big.Int, 64), ratOne: big.NewRat(1, 1)}
	c.powers[0] = c.one
	for i := 1; i < len(c.powers); i++ {
		c.powers[i] = new(big.Int).Mul(c.powers[i-1], c.ten)
	}
	return c
}}

type number struct {
	neg    bool
	digits []byte
	exp    int
}

func parseNumber(s string, buf []byte) (number, gen.ValueProblem) {
	var n number
	if s == "" {
		return n, ProblemNotANumber
	}
	switch s[0] {
	case '-':
		n.neg = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	mant, expPart, hasExp := s, "", false
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		mant, expPart, hasExp = s[:i], s[i+1:], true
	}
	intPart, frac, _ := strings.Cut(mant, ".")
	if intPart == "" && frac == "" || !digits(intPart) || !digits(frac) {
		return n, ProblemNotANumber
	}
	if hasExp {
		unsigned := strings.TrimLeft(expPart, "+-")
		if unsigned == "" || len(expPart)-len(unsigned) > 1 || !digits(unsigned) {
			return n, ProblemNotANumber
		}
		e, err := strconv.Atoi(expPart)
		if err != nil || e > maxExponent || e < -maxExponent {
			return n, ProblemOutOfRange
		}
		n.exp = e
	}
	n.exp -= len(frac)
	buf = append(append(buf[:0], intPart...), frac...)
	for len(buf) > 0 && buf[0] == '0' {
		buf = buf[1:]
	}
	n.digits = buf
	return n, ""
}

func ParseDecimal(s string) (Decimal, gen.ValueProblem) {
	var d Decimal
	var buf [32]byte
	n, p := parseNumber(s, buf[:0])
	if p != "" {
		return d, p
	}
	switch {
	case len(n.digits) <= 19:
		var v uint64
		for _, c := range n.digits {
			v = v*10 + uint64(c-'0')
		}
		d.coef.SetUint64(v)
	default:
		d.coef.SetString(string(n.digits), 10)
	}
	d.exp = n.exp
	if n.neg {
		d.coef.Neg(&d.coef)
	}
	return d, ""
}

func (n number) roundAt(exp int, mode gen.RoundingMode) number {
	if n.exp >= exp {
		if len(n.digits) > 0 {
			for range n.exp - exp {
				n.digits = append(n.digits, '0')
			}
		}
		n.exp = exp
		return n
	}
	drop := exp - n.exp
	kept, dropped := []byte(nil), n.digits
	if drop < len(n.digits) {
		kept, dropped = n.digits[:len(n.digits)-drop], n.digits[len(n.digits)-drop:]
	}
	half := -1
	if drop == len(dropped) {
		switch {
		case dropped[0] > '5':
			half = 1
		case dropped[0] == '5':
			half = 0
			if strings.Trim(string(dropped[1:]), "0") != "" {
				half = 1
			}
		}
	}
	zero := strings.Trim(string(dropped), "0") == ""
	odd := len(kept) > 0 && kept[len(kept)-1]&1 == 1
	out := number{neg: n.neg, exp: exp, digits: kept}
	if roundAway(mode, n.neg, zero, odd, half) {
		out.digits = increment(kept)
	}
	return out
}

func increment(d []byte) []byte {
	for i := len(d) - 1; i >= 0; i-- {
		if d[i] < '9' {
			d[i]++
			return d
		}
		d[i] = '0'
	}
	return append([]byte{'1'}, d...)
}

func (n number) roundSignificant(sig int, mode gen.RoundingMode) number {
	if len(n.digits) == 0 {
		return n.roundAt(min(n.exp, 0), mode)
	}
	r := n.roundAt(n.exp+len(n.digits)-sig, mode)
	// A carry (999.96 to 1000.0) adds a digit; the extra one is a zero to drop, as java.math.BigDecimal.round of
	// Java 25 does.
	if len(r.digits) > sig {
		r.digits = r.digits[:len(r.digits)-1]
		r.exp++
	}
	return r
}

func digits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func pow10(n int) *big.Int {
	c := bigs.get()
	if n < len(c.powers) {
		return c.powers[n]
	}
	return new(big.Int).Exp(c.ten, big.NewInt(int64(n)), nil)
}

func absDigits(x *big.Int, buf []byte) []byte {
	if x.IsInt64() {
		v := x.Int64()
		if v < 0 {
			return strconv.AppendUint(buf, uint64(-v), 10)
		}
		return strconv.AppendUint(buf, uint64(v), 10)
	}
	b := x.Append(buf, 10)
	if len(b) > len(buf) && b[len(buf)] == '-' {
		return append(b[:len(buf)], b[len(buf)+1:]...)
	}
	return b
}

func align(a, b *Decimal) (x, y *big.Int, exp int) {
	exp = min(a.exp, b.exp)
	x, y = &a.coef, &b.coef
	if a.exp > exp {
		x = new(big.Int).Mul(&a.coef, pow10(a.exp-exp))
	}
	if b.exp > exp {
		y = new(big.Int).Mul(&b.coef, pow10(b.exp-exp))
	}
	return x, y, exp
}

func (d *Decimal) Sign() int { return d.coef.Sign() }

func (d *Decimal) Neg() Decimal {
	var r Decimal
	r.coef.Neg(&d.coef)
	r.exp = d.exp
	return r
}

func (d *Decimal) Mul(e *Decimal) Decimal {
	var r Decimal
	r.coef.Mul(&d.coef, &e.coef)
	r.exp = d.exp + e.exp
	return r
}

func roundAway(mode gen.RoundingMode, neg, zero, odd bool, half int) bool {
	switch mode {
	case gen.RoundingModeUp:
		return !zero
	case gen.RoundingModeDown:
		return false
	case gen.RoundingModeCeiling:
		return !zero && !neg
	case gen.RoundingModeFloor:
		return !zero && neg
	case gen.RoundingModeHalfUp:
		return half >= 0
	case gen.RoundingModeHalfDown:
		return half > 0
	case gen.RoundingModeHalfEven:
		return half > 0 || half == 0 && odd
	case gen.RoundingModeHalfCeiling:
		return half > 0 || half == 0 && !neg
	case gen.RoundingModeHalfFloor:
		return half > 0 || half == 0 && neg
	}
	return false
}

func divRound(x, m *big.Int, mode gen.RoundingMode) *big.Int {
	q := new(big.Int)
	divRoundInto(q, x, m, mode)
	return q
}

func divRoundInto(q, x, m *big.Int, mode gen.RoundingMode) bool {
	var r big.Int
	q.QuoRem(x, m, &r)
	if r.Sign() == 0 {
		return true
	}
	twice := r.Abs(&r)
	twice.Lsh(twice, 1)
	if roundAway(mode, x.Sign() < 0, false, q.Bit(0) == 1, twice.Cmp(m)) {
		if x.Sign() < 0 {
			q.Sub(q, bigs.get().one)
		} else {
			q.Add(q, bigs.get().one)
		}
	}
	return false
}

func (d *Decimal) RoundTo(unit *Decimal, mode gen.RoundingMode) Decimal {
	x, m, _ := align(d, unit)
	q := divRound(x, m, mode)
	var r Decimal
	r.coef.Mul(q, &unit.coef)
	r.exp = unit.exp
	return r
}

func (d *Decimal) RoundExp(exp int, mode gen.RoundingMode) Decimal {
	var r Decimal
	r.exp = exp
	switch {
	case d.exp == exp:
		r.coef.Set(&d.coef)
	case d.exp > exp:
		r.coef.Mul(&d.coef, pow10(d.exp-exp))
	default:
		r.coef.Set(divRound(&d.coef, pow10(exp-d.exp), mode))
	}
	return r
}

func (d *Decimal) String() string {
	var buf [24]byte
	return number{neg: d.coef.Sign() < 0, digits: absDigits(&d.coef, buf[:0]), exp: d.exp}.String()
}

func (n number) String() string {
	digs := n.digits
	for len(digs) > 0 && digs[0] == '0' {
		digs = digs[1:]
	}
	if n.exp >= 0 && len(digs) == 0 {
		return "0"
	}
	var b strings.Builder
	b.Grow(len(digs) + 3 + max(n.exp, -n.exp-len(digs), 0))
	if n.neg && len(digs) > 0 {
		b.WriteByte('-')
	}
	switch {
	case n.exp >= 0:
		b.Write(digs)
		for range n.exp {
			b.WriteByte('0')
		}
	case len(digs) > -n.exp:
		b.Write(digs[:len(digs)+n.exp])
		b.WriteByte('.')
		b.Write(digs[len(digs)+n.exp:])
	default:
		b.WriteString("0.")
		for range -n.exp - len(digs) {
			b.WriteByte('0')
		}
		b.Write(digs)
	}
	return b.String()
}
