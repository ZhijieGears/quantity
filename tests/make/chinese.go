package main

import (
	"math/big"
	"slices"
	"strings"
	"time"
)

// Chinese financial capitals by 中国人民银行《支付结算办法》附一《正确填写票据和结算凭证的基本《规定》》
// (https://www.pbc.gov.cn/zhifujiesuansi/128525/128527/2025120610452952780/index.html), cited below as 《规定》 with its
// item numbers.

var capitalDigits = []string{"零", "壹", "贰", "叁", "肆", "伍", "陆", "柒", "捌", "玖"}

// smallUnits are the units inside a group of four digits; 《规定》一 lists 拾、佰、仟、万、亿.
var smallUnits = []string{"", "拾", "佰", "仟"}

// chineseForm chooses among the forms 《规定》五 allows for one amount.
type chineseForm struct {
	zeroAtWan  bool // 《规定》五(三): 万位 0 (with the zeros above it) and 千位 not 0: one 零 or none
	zeroAtYuan bool // 《规定》五(三): 元位 0 and 角位 not 0: one 零 after 元 or none
	zhengJiao  bool // 《规定》二: 整 (正) after 角 may be left out
}

// writeCapitals writes a non-negative amount of whole 分 (fen) below 10^18 in the form f.
//
// Integer part: each nonzero digit with its unit (拾佰仟 inside a group of four; 万 after the group 10^4, 亿 after 10^8, 万
// again after 10^12 so that 10^12 reads 壹万亿); tens start with 壹 (contract quantity 0.2.0: 壹拾元整). Zeros between nonzero
// digits are one 零 (《规定》五(一)、(二)); zeros at the end of the integer part are not read. Where the zeros end at 万位 and 千位
// is not 0, 《规定》五(三) allows one 零 or none. 元 follows the integer part; an amount below 1 元 with 角 or 分 has no integer
// part and no 元 (人民币伍角).
//
// Decimals: 整 after 元 when there are no 角 and 分 (《规定》二); 零 after 元 when 元位 is 0 and 角 is not (《规定》五(三) allows it or
// none) and when 角 is 0 and 分 is not (《规定》五(四), required); nothing after 分 (《规定》二).
func writeCapitals(fen *big.Int, f chineseForm) string {
	q, r := new(big.Int).QuoRem(fen, big.NewInt(100), new(big.Int))
	jiao, fenDigit := int(r.Int64())/10, int(r.Int64())%10
	digits := q.String()
	var b strings.Builder
	hasInteger := q.Sign() != 0 || (jiao == 0 && fenDigit == 0)
	if q.Sign() == 0 && hasInteger {
		b.WriteString("零")
	}
	if q.Sign() != 0 {
		n := len(digits)
		lastNonzero := -1
		for i := range n {
			pos := n - 1 - i
			d := int(digits[i] - '0')
			if d != 0 {
				if lastNonzero > pos+1 {
					exempt := pos == 3 && lastNonzero > 4
					if !exempt || f.zeroAtWan {
						b.WriteString("零")
					}
				}
				b.WriteString(capitalDigits[d] + smallUnits[pos%4])
				lastNonzero = pos
			}
			if pos > 0 && pos%4 == 0 && groupNonzero(digits, pos) {
				b.WriteString(map[int]string{4: "万", 8: "亿", 12: "万"}[pos])
			}
		}
	}
	yuanZero := len(digits) > 0 && digits[len(digits)-1] == '0'
	if hasInteger {
		b.WriteString("元")
	}
	switch {
	case jiao == 0 && fenDigit == 0:
		b.WriteString("整")
	case jiao != 0:
		if q.Sign() != 0 && yuanZero && f.zeroAtYuan {
			b.WriteString("零")
		}
		b.WriteString(capitalDigits[jiao] + "角")
		if fenDigit != 0 {
			b.WriteString(capitalDigits[fenDigit] + "分")
		} else if f.zhengJiao {
			b.WriteString("整")
		}
	default:
		if q.Sign() != 0 {
			b.WriteString("零")
		}
		b.WriteString(capitalDigits[fenDigit] + "分")
	}
	return b.String()
}

// groupNonzero tells whether the marker after position pos (万 at 4 and 12, 亿 at 8; 《规定》一) is written: 万 when its group
// of four digits is not all zero; 亿 when any digit from 10^8 up is not zero (壹仟贰佰叁拾肆万亿).
func groupNonzero(digits string, pos int) bool {
	n := len(digits)
	hi := pos + 3
	if pos == 8 {
		hi = n - 1
	}
	for p := pos; p <= hi && p < n; p++ {
		if digits[n-1-p] != '0' {
			return true
		}
	}
	return false
}

var canonicalForm = chineseForm{zeroAtWan: false, zeroAtYuan: true, zhengJiao: false}

func prefixOf(params obj) string {
	if p, ok := params["prefix"]; ok {
		return asText(p)
	}
	return "人民币" // ChineseAmountsRequest.prefix of contract quantity 0.2.0 (《规定》四)
}

// opWriteChineseAmount is writeChineseAmounts of contract/openapi.yaml (quantity 0.2.0): the prefix, 负 for a negative
// amount, then the capitals in the contract's form: no 零 at 万位 where 《规定》五(三) allows leaving it out (壹拾万柒仟元), 零 after 元
// (壹仟陆佰捌拾元零叁角贰分), no 整 after 角. Amounts have at most two decimal places and are below 10^16.
func opWriteChineseAmount(params obj, value any) obj {
	d, p := parseDecimal(asText(value))
	if p != "" {
		return problem(p)
	}
	fen := new(big.Rat).Mul(d.value, big.NewRat(100, 1))
	if !fen.IsInt() {
		return problem("too_many_places")
	}
	n := new(big.Int).Abs(fen.Num())
	if n.Cmp(new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)) >= 0 {
		return problem("out_of_range")
	}
	sign := ""
	if fen.Sign() < 0 {
		sign = "负"
	}
	return obj{"text": prefixOf(params) + sign + writeCapitals(n, canonicalForm)}
}

// variants maps the other characters 《规定》一 and 二 accept to the ones written: the traditional 貳 陸 億 萬 圓, 圆 for 元 and 正
// for 整.
var variants = strings.NewReplacer("貳", "贰", "陸", "陆", "億", "亿", "萬", "万", "圓", "元", "圆", "元", "正", "整")

// opReadChineseAmount is readChineseAmounts of contract/openapi.yaml (quantity 0.2.0): a text is read when it is, after
// the variants of 《规定》一 and 二, one of the forms writeCapitals gives for its value under the choices 《规定》五(三) and 二
// allow, with or without the prefix.
func opReadChineseAmount(params obj, value any) obj {
	text := variants.Replace(asText(value))
	if prefix := variants.Replace(prefixOf(params)); prefix != "" {
		text = strings.TrimPrefix(text, prefix)
	}
	negative := false
	if rest, ok := strings.CutPrefix(text, "负"); ok {
		negative, text = true, rest
	}
	fen, ok := capitalsValue(text)
	if !ok || fen.Cmp(new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)) >= 0 {
		return problem("not_recognized")
	}
	for _, f := range []chineseForm{
		{false, false, false},
		{false, false, true},
		{false, true, false},
		{false, true, true},
		{true, false, false},
		{true, false, true},
		{true, true, false},
		{true, true, true},
	} {
		if writeCapitals(fen, f) == text {
			r := new(big.Rat).SetFrac(fen, big.NewInt(100))
			if negative {
				r.Neg(r)
			}
			return obj{"number": format(r, 2)}
		}
	}
	return problem("not_recognized")
}

// capitalsValue reads (for opReadChineseAmount, 《规定》一) the value a text of capitals would have, in 分, without judging
// its form; the form is judged by writing that value again.
func capitalsValue(text string) (*big.Int, bool) {
	total := new(big.Int)
	wan := new(big.Int)
	section := int64(0)
	digit := int64(-1)
	var fen int64
	afterYuan := false
	for _, r := range text {
		c := string(r)
		if i := slices.Index(capitalDigits, c); i >= 0 {
			if digit > 0 {
				return nil, false
			}
			digit = int64(i)
			continue
		}
		switch c {
		case "拾", "佰", "仟":
			if digit <= 0 || afterYuan {
				return nil, false
			}
			section += digit * map[string]int64{"拾": 10, "佰": 100, "仟": 1000}[c]
			digit = -1
		case "万":
			if afterYuan {
				return nil, false
			}
			v := section + max(digit, 0)
			wan.Add(wan, big.NewInt(v))
			wan.Mul(wan, big.NewInt(10000))
			section, digit = 0, -1
		case "亿":
			if afterYuan {
				return nil, false
			}
			total.Add(total, wan)
			total.Add(total, big.NewInt(section+max(digit, 0)))
			total.Mul(total, big.NewInt(100000000))
			wan.SetInt64(0)
			section, digit = 0, -1
		case "元":
			if afterYuan {
				return nil, false
			}
			total.Add(total, wan)
			total.Add(total, big.NewInt(section+max(digit, 0)))
			section, digit, afterYuan = 0, -1, true
		case "角", "分":
			if digit <= 0 {
				return nil, false
			}
			fen += digit * map[string]int64{"角": 10, "分": 1}[c]
			digit = -1
		case "整":
		default:
			return nil, false
		}
	}
	if !afterYuan {
		total.Add(total, wan)
		total.Add(total, big.NewInt(section))
		if digit > 0 {
			return nil, false
		}
	}
	return total.Mul(total, big.NewInt(100)).Add(total, big.NewInt(fen)), true
}

// datePart writes a month or day of the date of issue by 《规定》七: 零 before the months 壹, 贰 and 壹拾 and before the days 壹
// to 玖 and 壹拾, 贰拾, 叁拾; 壹 before 拾壹 to 拾玖 (and, by the contract, before the months 拾壹 and 拾贰).
func datePart(n int) string {
	tens, ones := n/10, n%10
	s := ""
	if tens > 0 {
		s = capitalDigits[tens] + "拾"
	}
	if ones > 0 {
		s += capitalDigits[ones]
	}
	return s
}

func writeDate(t time.Time) string {
	var b strings.Builder
	for _, c := range t.Format("2006") {
		b.WriteString(capitalDigits[c-'0']) // 《规定》七 and contract: the year digit by digit
	}
	m, d := int(t.Month()), t.Day()
	b.WriteString("年")
	if m == 1 || m == 2 || m == 10 {
		b.WriteString("零")
	}
	b.WriteString(datePart(m) + "月")
	if d <= 9 || d == 10 || d == 20 || d == 30 {
		b.WriteString("零")
	}
	return b.String() + datePart(d) + "日"
}

// opWriteChineseDate is writeChineseDates of contract/openapi.yaml (quantity 0.2.0).
func opWriteChineseDate(_ obj, value any) obj {
	t, err := time.Parse(time.DateOnly, asText(value))
	if err != nil {
		panic("the input has no date: " + asText(value))
	}
	return obj{"text": writeDate(t)}
}

// opReadChineseDate is readChineseDates of contract/openapi.yaml (quantity 0.2.0): only the form writeChineseDates
// writes; anything else, a date that does not exist included, is not_recognized. Every date of four-digit years is
// tried by its year, month and day.
func opReadChineseDate(_ obj, value any) obj {
	text := asText(value)
	year, rest, ok := strings.Cut(text, "年")
	if !ok {
		return problem("not_recognized")
	}
	y := 0
	runes := []rune(year)
	if len(runes) != 4 {
		return problem("not_recognized")
	}
	for _, r := range runes {
		i := slices.Index(capitalDigits, string(r))
		if i < 0 {
			return problem("not_recognized")
		}
		y = y*10 + i
	}
	for m := 1; m <= 12; m++ {
		for d := 1; d <= 31; d++ {
			t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
			if t.Month() != time.Month(m) {
				break
			}
			if writeDate(t) == year+"年"+rest {
				return obj{"date": t.Format(time.DateOnly)}
			}
		}
	}
	return problem("not_recognized")
}
