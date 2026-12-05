package ops

import (
	"math/big"
	"strings"
	"unicode/utf8"
)

type numberSymbols struct {
	decimal, group, minus string
	digits                [10]string
}

var latinSymbols = &numberSymbols{decimal: ".", group: ",", minus: "-", digits: [10]string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}}

func newNumberSymbols(decimal, group, minus, digits string) *numberSymbols {
	s := &numberSymbols{decimal: decimal, group: group, minus: minus}
	i := 0
	for _, r := range digits {
		if i < 10 {
			s.digits[i] = string(r)
		}
		i++
	}
	if i != 10 {
		return latinSymbols
	}
	return s
}

type numberFormat struct {
	minInt, minFrac, maxFrac int
	primary, secondary       int
}

func newNumberFormat(pattern string) *numberFormat {
	f := &numberFormat{}
	intPart, frac, _ := strings.Cut(pattern, ".")
	f.minInt = strings.Count(intPart, "0")
	if groups := strings.Split(intPart, ","); len(groups) > 1 {
		f.primary = len(groups[len(groups)-1])
		f.secondary = f.primary
		if len(groups) > 2 {
			f.secondary = len(groups[len(groups)-2])
		}
	}
	f.minFrac = strings.Count(frac, "0")
	f.maxFrac = f.minFrac + strings.Count(frac, "#")
	return f
}

func (f *numberFormat) format(x *big.Rat, sym *numberSymbols) string {
	d, _ := ratAt(x, -f.maxFrac, "half_even")
	n := number{neg: d.coef.Sign() < 0, digits: absDigits(&d.coef, nil), exp: d.exp}
	digits := string(n.digits)
	if len(digits) < f.maxFrac+1 {
		digits = strings.Repeat("0", f.maxFrac+1-len(digits)) + digits
	}
	intDigits, frac := digits[:len(digits)-f.maxFrac], digits[len(digits)-f.maxFrac:]
	intDigits = strings.TrimLeft(intDigits, "0")
	if len(intDigits) < f.minInt {
		intDigits = strings.Repeat("0", f.minInt-len(intDigits)) + intDigits
	}
	for len(frac) > f.minFrac && frac[len(frac)-1] == '0' {
		frac = frac[:len(frac)-1]
	}
	var b strings.Builder
	if n.neg && strings.Trim(intDigits+frac, "0") != "" {
		b.WriteString(sym.minus)
	}
	for i := 0; i < len(intDigits); i++ {
		left := len(intDigits) - i
		if i > 0 && f.primary > 0 && left >= f.primary && (left-f.primary)%f.secondary == 0 {
			b.WriteString(sym.group)
		}
		b.WriteString(sym.digits[intDigits[i]-'0'])
	}
	if frac != "" {
		b.WriteString(sym.decimal)
		for i := 0; i < len(frac); i++ {
			b.WriteString(sym.digits[frac[i]-'0'])
		}
	}
	return b.String()
}

func digitAt(s string, sym *numberSymbols) (int, int) {
	for d, ds := range sym.digits {
		if strings.HasPrefix(s, ds) {
			return d, len(ds)
		}
	}
	if r, size := utf8.DecodeRuneInString(s); r >= '0' && r <= '9' {
		return int(r - '0'), size
	}
	return -1, 0
}

func (f *numberFormat) parse(s string, sym *numberSymbols) parsed {
	var digits []byte
	n, used, places, point := 0, 0, 0, false
	neg := false
	for _, m := range []string{sym.minus, "-"} {
		if m != "" && strings.HasPrefix(s, m) {
			neg, n = true, len(m)
			break
		}
	}
	for n < len(s) {
		if d, size := digitAt(s[n:], sym); d >= 0 {
			digits = append(digits, "0123456789"[d])
			n += size
			used = n
			if point {
				places++
			}
			continue
		}
		switch {
		case !point && sym.group != "" && strings.HasPrefix(s[n:], sym.group) && len(digits) > 0:
			n += len(sym.group)
		case !point && strings.HasPrefix(s[n:], sym.decimal) && len(digits) > 0:
			n += len(sym.decimal)
			point = true
		default:
			n = len(s)
		}
	}
	if len(digits) == 0 {
		return parsed{v: ratZero}
	}
	i, _ := new(big.Int).SetString(string(digits), 10)
	if neg {
		i.Neg(i)
	}
	return parsed{v: new(big.Rat).SetFrac(i, pow10(places)), n: used}
}
