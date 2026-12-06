package main

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"
)

// The rules of the People's Bank of China for filling in instruments and settlement vouchers (《正确填写票据和结算凭证的
// 基本规定》, annex 1 of 《支付结算办法》, 银发〔1997〕393号,
// https://www.pbc.gov.cn/zhifujiesuansi/128525/128527/2025120610452952780/index.html): rule 2 (2) the capitals,
// (3) 整 or 正 after 元 and none needed after 角, (4) 人民币 before the amount, (5) 零 for zeros between digits and
// one 零 for several, and a 零 that may be written or left out where the 万 or 元 digit is 0 and the 仟 or 角 digit is
// not, (6) 壹 before 拾, (7) the date of issue.
var capitals = []rune("零壹贰叁肆伍陆柒捌玖")

const defaultPrefix = "人民币"

// writeSection writes 1 ≤ n < 10^8 with 万 between its two halves; zeros keeps the 零 of 《正确填写票据和结算凭证的基本规定》 rule 2 (5) that
// may be left out when the 万 digit is 0 and the 仟 digit is not.
func writeSection(n int64, zeros bool) string {
	if n >= 10000 {
		hi, lo := n/10000, n%10000
		s := writeFour(hi) + "万"
		switch {
		case lo == 0:
		case lo < 1000 || hi%10 == 0 && zeros:
			s += "零" + writeFour(lo)
		default:
			s += writeFour(lo)
		}
		return s
	}
	return writeFour(n)
}

// writeFour writes 1 ≤ n < 10^4 by 《正确填写票据和结算凭证的基本规定》 rule 2 (5) and (6): one 零 for the zeros between digits, 壹拾 for ten.
func writeFour(n int64) string {
	var b strings.Builder
	digits := []int64{n / 1000, n / 100 % 10, n / 10 % 10, n % 10}
	unit := []string{"仟", "佰", "拾", ""}
	started, zero := false, false
	for i, d := range digits {
		if d == 0 {
			zero = started
			continue
		}
		if zero {
			b.WriteString("零")
			zero = false
		}
		b.WriteRune(capitals[d])
		b.WriteString(unit[i])
		started = true
	}
	return b.String()
}

// writeYuan writes the whole 元 of an amount below 10^16 (https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./amounts/chinese): 亿 after the part
// above 10^8 (万亿 for 10^12).
func writeYuan(n int64, zeros bool) string {
	if n >= 100000000 {
		hi, lo := n/100000000, n%100000000
		s := writeSection(hi, zeros) + "亿"
		switch {
		case lo == 0:
		case lo < 10000000 || hi%10 == 0 && zeros:
			s += "零" + writeSection(lo, zeros)
		default:
			s += writeSection(lo, zeros)
		}
		return s
	}
	return writeSection(n, zeros)
}

type form struct {
	zeros, yuanZero, zhengAfterJiao bool
	zheng, yuan                     string
}

// amountForms writes an amount of fen in every form 《正确填写票据和结算凭证的基本规定》 rule 2 allows; the first is the one
// writeChineseAmounts writes (https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./amounts/chinese).
func amountForms(fen *big.Int, prefix string) []string {
	neg := fen.Sign() < 0
	f := new(big.Int).Abs(fen).Int64()
	yuan, jiao, fenD := f/100, f/10%10, f%10
	var out []string
	for _, fm := range []form{
		{false, true, false, "整", "元"},
		{false, false, false, "整", "元"},
		{true, true, false, "整", "元"},
		{true, false, false, "整", "元"},
		{false, true, true, "整", "元"},
		{false, false, true, "整", "元"},
		{false, true, false, "正", "元"},
		{false, true, false, "整", "圆"},
		{false, true, false, "正", "圆"},
		{false, false, true, "正", "圆"},
		{false, true, true, "正", "圆"},
	} {
		var b strings.Builder
		if yuan > 0 {
			b.WriteString(writeYuan(yuan, fm.zeros) + fm.yuan)
		} else if jiao == 0 && fenD == 0 {
			b.WriteString("零" + fm.yuan)
		}
		switch {
		case jiao == 0 && fenD == 0:
			b.WriteString(fm.zheng)
		case jiao == 0:
			if yuan > 0 {
				b.WriteString("零")
			}
			b.WriteString(string(capitals[fenD]) + "分")
		default:
			if yuan > 0 && yuan%10 == 0 && fm.yuanZero {
				b.WriteString("零")
			}
			b.WriteString(string(capitals[jiao]) + "角")
			if fenD > 0 {
				b.WriteString(string(capitals[fenD]) + "分")
			} else if fm.zhengAfterJiao {
				b.WriteString(fm.zheng)
			}
		}
		s := b.String()
		if neg {
			s = "负" + s
		}
		if !slices.Contains(out, prefix+s) {
			out = append(out, prefix+s)
		}
	}
	return out
}

func prefixOf(p obj) string {
	if s, ok := p["prefix"].(string); ok {
		return s
	}
	return defaultPrefix
}

// opWriteChineseAmount: https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./amounts/chinese.
func opWriteChineseAmount(p obj, v any) obj {
	x, prob := parseDec(asText(v))
	if prob != "" {
		return problem(prob)
	}
	fen := new(big.Rat).Mul(x.r, big.NewRat(100, 1))
	if !fen.IsInt() {
		return problem("too_many_places")
	}
	if new(big.Rat).Abs(x.r).Cmp(pow10(16)) >= 0 {
		return problem("out_of_range")
	}
	return obj{"text": amountForms(fen.Num(), prefixOf(p))[0]}
}

var capitalValue = map[rune]int64{'零': 0, '壹': 1, '贰': 2, '叁': 3, '肆': 4, '伍': 5, '陆': 6, '柒': 7, '捌': 8, '玖': 9}

func readLoosely(text string) (*big.Int, bool) {
	neg := strings.HasPrefix(text, "负")
	text = strings.TrimPrefix(text, "负")
	var total, wan, sec, num, fen int64
	for _, r := range text {
		switch r {
		case '拾':
			sec += max(num, 1) * 10
			num = 0
		case '佰':
			sec += num * 100
			num = 0
		case '仟':
			sec += num * 1000
			num = 0
		case '万':
			wan, sec, num = sec+num, 0, 0
		case '亿':
			total = (total + wan*10000 + sec + num) * 100000000
			wan, sec, num = 0, 0, 0
		case '元', '圆':
			total += wan*10000 + sec + num
			wan, sec, num = 0, 0, 0
			fen = total * 100
		case '角':
			fen += num * 10
			num = 0
		case '分':
			fen += num
			num = 0
		case '整', '正':
		default:
			d, ok := capitalValue[r]
			if !ok {
				return nil, false
			}
			num = d
		}
	}
	n := big.NewInt(fen)
	if neg {
		n.Neg(n)
	}
	return n, true
}

// opReadChineseAmount: https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./amounts/chinese/read; a text is read when it is one of the forms of
// the value it would have.
func opReadChineseAmount(p obj, v any) obj {
	text := asText(v)
	prefix := prefixOf(p)
	for _, t := range []string{text, prefix + text} {
		fen, ok := readLoosely(strings.TrimPrefix(t, prefix))
		if ok && slices.Contains(amountForms(fen, prefix), t) {
			return obj{"number": format(fen, 2)}
		}
	}
	return problem("not_recognized")
}

// writeDate: 《正确填写票据和结算凭证的基本规定》 rule 2 (7): the year digit by digit; 零 before the months 壹, 贰 and 壹拾 and before the days
// 壹 to 玖 and 壹拾, 贰拾, 叁拾; 壹 before 拾 for the days 拾壹 to 拾玖.
func writeDate(t time.Time) string {
	var b strings.Builder
	for _, d := range fmt.Sprintf("%04d", t.Year()) {
		b.WriteRune(capitals[d-'0'])
	}
	b.WriteString("年")
	two := func(n int) string {
		s := ""
		if n >= 10 {
			s = string(capitals[n/10]) + "拾"
		}
		if n%10 > 0 {
			s += string(capitals[n%10])
		}
		return s
	}
	m := int(t.Month())
	if m == 1 || m == 2 || m == 10 {
		b.WriteString("零")
	}
	b.WriteString(two(m) + "月")
	d := t.Day()
	if d < 10 || d%10 == 0 {
		b.WriteString("零")
	}
	b.WriteString(two(d) + "日")
	return b.String()
}

// opWriteChineseDate: https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./dates/chinese.
func opWriteChineseDate(_ obj, v any) obj {
	t, err := time.Parse(time.DateOnly, asText(v))
	if err != nil {
		panic(err)
	}
	return obj{"text": writeDate(t)}
}

// opReadChineseDate: https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./dates/chinese/read: only the form writeChineseDates writes, so the
// reference looks for the day of the year written first whose writing is the text.
func opReadChineseDate(_ obj, v any) obj {
	text := asText(v)
	runes := []rune(text)
	if len(runes) < 5 {
		return problem("not_recognized")
	}
	year := 0
	for _, r := range runes[:4] {
		d, ok := capitalValue[r]
		if !ok {
			return problem("not_recognized")
		}
		year = year*10 + int(d)
	}
	for t := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC); t.Year() == year; t = t.AddDate(0, 0, 1) {
		if writeDate(t) == text {
			return obj{"date": t.Format(time.DateOnly)}
		}
	}
	return problem("not_recognized")
}
