package ops

import (
	"strconv"
	"strings"
	"time"

	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/quantity/gen"
)

type Currencies struct {
	p *datapack.Pack
}

func NewCurrencies(p *datapack.Pack) *Currencies { return &Currencies{p: p} }

type currency struct {
	status gen.CurrencyResultStatus
	row    int
}

func (c *Currencies) find(value string, day int64) currency {
	value = strings.ToUpper(strings.TrimSpace(value))
	key := "code"
	if digits(value) {
		key = "numeric"
	}
	var buf [8]int
	rows := c.p.Find(key, value, buf[:0])
	if len(rows) == 0 {
		return currency{status: gen.CurrencyResultStatusUnknown}
	}
	before, after := -1, -1
	var beforeTo, afterFrom int64
	for _, r := range rows {
		from, to := c.p.Period(r)
		switch {
		case from <= day && day < to:
			return currency{status: gen.CurrencyResultStatusValid, row: r}
		case to <= day && (before < 0 || to > beforeTo):
			before, beforeTo = r, to
		case from > day && (after < 0 || from < afterFrom):
			after, afterFrom = r, from
		}
	}
	if before >= 0 {
		return currency{status: gen.CurrencyResultStatusWithdrawn, row: before}
	}
	return currency{status: gen.CurrencyResultStatusNotYetValid, row: after}
}

func (c *Currencies) minorUnits(row int) (int, bool) {
	n, err := strconv.Atoi(c.p.Value(row, "minor_units"))
	return n, err == nil
}

func optString(s string) gen.OptString {
	if s == "" {
		return gen.OptString{}
	}
	return gen.NewOptString(s)
}

func (c *Currencies) Describe(day int64, value string) gen.CurrencyResult {
	cur := c.find(value, day)
	r := gen.CurrencyResult{Status: cur.status}
	if cur.status == gen.CurrencyResultStatusUnknown {
		return r
	}
	r.Code = optString(c.p.Value(cur.row, "code"))
	r.Numeric = optString(c.p.Value(cur.row, "numeric"))
	r.Name = optString(c.p.Value(cur.row, "name"))
	if n, ok := c.minorUnits(cur.row); ok {
		r.MinorUnits = gen.NewOptInt(n)
	}
	from, to := c.p.Period(cur.row)
	if from != datapack.OpenFrom {
		r.ValidFrom = gen.NewOptDate(datapack.DayTime(from))
	}
	if to != datapack.OpenTo {
		r.ValidTo = gen.NewOptDate(datapack.DayTime(to))
	}
	return r
}

func amountProblem(p gen.ValueProblem) gen.AmountResult {
	return gen.AmountResult{Problem: gen.NewOptValueProblem(p)}
}

func (c *Currencies) inUse(value string, day int64) (row, places int, problem gen.ValueProblem) {
	cur := c.find(value, day)
	switch cur.status {
	case gen.CurrencyResultStatusUnknown:
		return 0, 0, ProblemUnknownCurrency
	case gen.CurrencyResultStatusWithdrawn, gen.CurrencyResultStatusNotYetValid:
		return 0, 0, ProblemCurrencyNotInUse
	case gen.CurrencyResultStatusValid:
	}
	places, ok := c.minorUnits(cur.row)
	if !ok {
		return 0, 0, ProblemNoMinorUnit
	}
	return cur.row, places, ""
}

func (c *Currencies) roundIn(d *Decimal, value string, day int64, mode gen.RoundingMode) gen.AmountResult {
	row, places, p := c.inUse(value, day)
	if p != "" {
		return amountProblem(p)
	}
	r := d.RoundExp(-places, mode)
	return gen.AmountResult{Amount: gen.NewOptString(r.String()), Currency: gen.NewOptString(c.p.Value(row, "code"))}
}

func (c *Currencies) Round(day int64, mode gen.RoundingMode, a gen.Amount) gen.AmountResult {
	d, p := ParseDecimal(string(a.Amount))
	if p != "" {
		return amountProblem(p)
	}
	return c.roundIn(&d, a.Currency, day, mode)
}

func (c *Currencies) Convert(day int64, mode gen.RoundingMode, v gen.Conversion) gen.AmountResult {
	amount, p := ParseDecimal(string(v.Amount))
	if p != "" {
		return amountProblem(p)
	}
	rate, p := ParseDecimal(string(v.Rate))
	if p != "" {
		return amountProblem(p)
	}
	if _, _, p := c.inUse(v.From, day); p != "" && p != ProblemNoMinorUnit {
		return amountProblem(p)
	}
	product := amount.Mul(&rate)
	return c.roundIn(&product, v.To, day, mode)
}

func Day(t time.Time) int64 { return datapack.Day(t) }
