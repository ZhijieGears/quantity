package ops

import (
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/ZhijieGears/quantity/gen"
)

// Chinese financial capitals (大写) follow the People's Bank of China, 《正确填写票据和结算凭证的基本规定》 (1997),
// rules 2 to 7.

var capitalDigits = []string{"零", "壹", "贰", "叁", "肆", "伍", "陆", "柒", "捌", "玖"}

const DefaultCapitalPrefix = "人民币"

func capitalBelow10000(n int64) string {
	var b strings.Builder
	zero, started := false, false
	for i, unit := range []string{"仟", "佰", "拾", ""} {
		d := n / power(10, 3-i) % 10
		if d == 0 {
			zero = zero || started
			continue
		}
		if zero {
			b.WriteString("零")
			zero = false
		}
		b.WriteString(capitalDigits[d] + unit)
		started = true
	}
	return b.String()
}

func capitalSplit(n, size int64, unit string, part func(int64) string) string {
	hi, lo := n/size, n%size
	s := ""
	if hi > 0 {
		s = part(hi) + unit
	}
	if lo > 0 {
		if hi > 0 && lo < size/10 {
			s += "零"
		}
		s += part(lo)
	}
	return s
}

func capitalBelow1e8(n int64) string { return capitalSplit(n, 10000, "万", capitalBelow10000) }

func capitalInteger(n int64) string { return capitalSplit(n, 100000000, "亿", capitalBelow1e8) }

func WriteChineseAmount(prefix, value string) gen.TextResult {
	d, p := ParseDecimal(value)
	if p != "" {
		return textProblem(p)
	}
	cents := new(big.Rat).Mul(decimalRat(&d), big.NewRat(100, 1))
	if !cents.IsInt() {
		return textProblem(ProblemTooManyPlaces)
	}
	c := new(big.Int).Abs(cents.Num())
	if !c.IsInt64() || c.Int64() >= 1e18 {
		return textProblem(ProblemOutOfRange)
	}
	n := c.Int64()
	yuan, jiao, fen := n/100, n/10%10, n%10
	var b strings.Builder
	b.WriteString(prefix)
	if cents.Sign() < 0 {
		b.WriteString("负")
	}
	if yuan > 0 {
		b.WriteString(capitalInteger(yuan) + "元")
	}
	switch {
	case jiao == 0 && fen == 0:
		if yuan == 0 {
			b.WriteString("零元")
		}
		b.WriteString("整")
	case jiao == 0:
		if yuan > 0 {
			b.WriteString("零")
		}
		b.WriteString(capitalDigits[fen] + "分")
	default:
		if yuan > 0 && yuan%10 == 0 {
			b.WriteString("零")
		}
		b.WriteString(capitalDigits[jiao] + "角")
		if fen > 0 {
			b.WriteString(capitalDigits[fen] + "分")
		}
	}
	return gen.TextResult{Text: gen.NewOptString(b.String())}
}

func capitalDigit(s string) (int64, int) {
	for d, c := range capitalDigits {
		if strings.HasPrefix(s, c) {
			return int64(d), len(c)
		}
	}
	return -1, 0
}

func capitalUnit(s string) int64 {
	switch s {
	case "拾":
		return 10
	case "佰":
		return 100
	case "仟":
		return 1000
	}
	return 0
}

func readCapitalInteger(s string) (int64, error) {
	var total, wan, section int64
	num, last := int64(-1), int64(0)
	zeroSince, wanSeen, sectionClosed := false, false, false
	bad := fmt.Errorf("not an amount: %q", s)
	pending := func() (int64, error) {
		if num < 0 {
			return 0, nil
		}
		if (last > 10 || last == 0 && sectionClosed) && !zeroSince {
			return 0, bad
		}
		return num, nil
	}
	for s != "" {
		if d, size := capitalDigit(s); d >= 0 {
			s = s[size:]
			if d == 0 {
				if num >= 0 || last == 0 && section == 0 && wan == 0 && total == 0 {
					return 0, bad
				}
				zeroSince = true
				continue
			}
			if num >= 0 {
				return 0, bad
			}
			num = d
			continue
		}
		unit := ""
		for _, u := range []string{"拾", "佰", "仟", "万", "亿"} {
			if strings.HasPrefix(s, u) {
				unit = u
				break
			}
		}
		if unit == "" {
			return 0, bad
		}
		s = s[len(unit):]
		switch unit {
		case "万", "亿":
			p, err := pending()
			if err != nil {
				return 0, err
			}
			v := section + p
			if unit == "万" {
				if v == 0 || wanSeen {
					return 0, bad
				}
				wan, wanSeen = v*10000, true
			} else {
				if v+wan == 0 && total == 0 {
					return 0, bad
				}
				total = (total + wan + v) * 100000000
				wan, wanSeen = 0, false
			}
			section, num, last, zeroSince, sectionClosed = 0, -1, 0, false, true
		default:
			u := capitalUnit(unit)
			if num < 0 || last != 0 && u >= last {
				return 0, bad
			}
			section += num * u
			num, last, zeroSince = -1, u, false
		}
	}
	p, err := pending()
	if err != nil {
		return 0, err
	}
	return total + wan + section + p, nil
}

func ReadChineseAmount(prefix, text string) gen.NumberResult {
	s := strings.TrimSpace(text)
	s = strings.TrimPrefix(s, prefix)
	neg := strings.HasPrefix(s, "负")
	s = strings.TrimPrefix(s, "负")
	var yuan int64
	rest := s
	if i := strings.IndexAny(s, "元圆"); i >= 0 {
		head := s[:i]
		rest = s[i+len("元"):]
		if head == "零" {
			if rest != "整" && rest != "正" {
				return numberProblem(ProblemNotRecognized)
			}
		} else {
			v, err := readCapitalInteger(head)
			if err != nil || head == "" {
				return numberProblem(ProblemNotRecognized)
			}
			yuan = v
		}
	}
	var jiao, fen int64
	whole := rest == "整" || rest == "正"
	if !whole {
		r := rest
		zero := false
		if yuan > 0 {
			r, zero = strings.CutPrefix(r, "零")
		}
		if d, size := capitalDigit(r); d > 0 && strings.HasPrefix(r[size:], "角") {
			jiao, r = d, r[size+len("角"):]
			if r == "整" || r == "正" {
				r = ""
			}
		}
		if d, size := capitalDigit(r); d > 0 && r[size:] == "分" {
			fen, r = d, ""
		}
		if r != "" || rest == "" || jiao == 0 && fen == 0 || yuan > 0 && jiao == 0 && !zero {
			return numberProblem(ProblemNotRecognized)
		}
	}
	if yuan == 0 && jiao == 0 && fen == 0 && !strings.HasPrefix(s, "零") {
		return numberProblem(ProblemNotRecognized)
	}
	cents := new(big.Int).SetInt64(yuan*100 + jiao*10 + fen)
	if neg {
		cents.Neg(cents)
	}
	d := Decimal{exp: -2}
	d.coef.Set(cents)
	return gen.NumberResult{Number: gen.NewOptString(d.String())}
}

func capitalMonth(m int) string {
	switch {
	case m <= 2:
		return "零" + capitalDigits[m]
	case m < 10:
		return capitalDigits[m]
	case m == 10:
		return "零壹拾"
	}
	return "壹拾" + capitalDigits[m-10]
}

func capitalDay(d int) string {
	switch {
	case d < 10:
		return "零" + capitalDigits[d]
	case d%10 == 0:
		return "零" + capitalDigits[d/10] + "拾"
	}
	return capitalDigits[d/10] + "拾" + capitalDigits[d%10]
}

func WriteChineseDate(t time.Time) gen.TextResult {
	y := t.Year()
	if y < 1 || y > 9999 {
		return textProblem(ProblemOutOfRange)
	}
	var b strings.Builder
	for _, c := range fmt.Sprintf("%04d", y) {
		b.WriteString(capitalDigits[c-'0'])
	}
	b.WriteString("年" + capitalMonth(int(t.Month())) + "月" + capitalDay(t.Day()) + "日")
	return gen.TextResult{Text: gen.NewOptString(b.String())}
}

type capitalDateNames struct{ months, days map[string]int }

var capitalDates = once[capitalDateNames]{build: func() capitalDateNames {
	t := capitalDateNames{months: map[string]int{}, days: map[string]int{}}
	for i := 1; i <= 12; i++ {
		t.months[capitalMonth(i)] = i
	}
	for i := 1; i <= 31; i++ {
		t.days[capitalDay(i)] = i
	}
	return t
}}

func ReadChineseDate(text string) gen.DateResult {
	fail := gen.DateResult{Problem: gen.NewOptValueProblem(ProblemNotRecognized)}
	s := strings.TrimSpace(text)
	year := 0
	for range 4 {
		d, size := capitalDigit(s)
		if d < 0 {
			return fail
		}
		year, s = year*10+int(d), s[size:]
	}
	ys, rest, ok := strings.Cut(s, "年")
	if !ok || ys != "" || year == 0 {
		return fail
	}
	ms, rest, ok := strings.Cut(rest, "月")
	if !ok {
		return fail
	}
	ds, rest, ok := strings.Cut(rest, "日")
	names := capitalDates.get()
	m, d := names.months[ms], names.days[ds]
	if !ok || rest != "" || m == 0 || d == 0 {
		return fail
	}
	t := time.Date(year, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if t.Day() != d {
		return fail
	}
	return gen.DateResult{Date: gen.NewOptDate(t)}
}
