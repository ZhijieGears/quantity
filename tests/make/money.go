package main

import (
	"encoding/csv"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type currencyRow struct {
	from, to, code, numeric, minor, name string
}

var currencyTable = sync.OnceValue(func() []currencyRow {
	f, err := os.Open(filepath.Join("tests", "data", "iso4217.csv"))
	if err != nil {
		panic(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		panic(err)
	}
	var out []currencyRow
	for _, r := range rows[1:] {
		out = append(out, currencyRow{r[0], r[1], r[2], r[3], r[4], r[5]})
	}
	return out
})

// lookup finds a code on a date as https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml components.schemas.CurrencyResult.status says.
func lookup(value, date string) (string, currencyRow) {
	value = strings.ToUpper(strings.TrimSpace(value))
	var rows []currencyRow
	for _, r := range currencyTable() {
		if r.code == value || r.numeric == value {
			rows = append(rows, r)
		}
	}
	if len(rows) == 0 {
		return "unknown", currencyRow{}
	}
	slices.SortFunc(rows, func(a, b currencyRow) int { return strings.Compare(a.from, b.from) })
	for _, r := range rows {
		if (r.from == "" || r.from <= date) && (r.to == "" || date < r.to) {
			return "valid", r
		}
	}
	if rows[0].from > date {
		return "not_yet_valid", rows[0]
	}
	return "withdrawn", rows[len(rows)-1]
}

func dateOf(p obj) string {
	if d := str(p, "date"); d != "" {
		return d
	}
	return time.Now().UTC().Format(time.DateOnly)
}

// opDescribeCurrency: https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./currencies/describe.
func opDescribeCurrency(p obj, v any) obj {
	status, r := lookup(asText(v), dateOf(p))
	out := obj{"status": status}
	if status == "unknown" {
		return out
	}
	out["code"], out["numeric"], out["name"] = r.code, r.numeric, r.name
	if n, err := strconv.Atoi(r.minor); err == nil {
		out["minor_units"] = n
	}
	if r.from != "" {
		out["valid_from"] = r.from
	}
	if r.to != "" {
		out["valid_to"] = r.to
	}
	return out
}

// inUse gives the minor units of a currency in use on a date, or the problem of https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml
// components.schemas.ValueProblem.
func inUse(code, date string) (currencyRow, int, string) {
	status, r := lookup(code, date)
	switch status {
	case "unknown":
		return r, 0, "unknown_currency"
	case "valid":
	default:
		return r, 0, "currency_not_in_use"
	}
	n, err := strconv.Atoi(r.minor)
	if err != nil {
		return r, 0, "no_minor_unit"
	}
	return r, n, ""
}

// opRoundAmount: https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./currencies/round.
func opRoundAmount(p obj, v any) obj {
	a := asObject(v)
	x, prob := parseDec(str(a, "amount"))
	if prob != "" {
		return problem(prob)
	}
	r, minor, prob := inUse(str(a, "currency"), dateOf(p))
	if prob != "" {
		return problem(prob)
	}
	return obj{"amount": format(roundAt(x.r, minor, str(p, "mode")), minor), "currency": r.code}
}

// opConvertCurrency: https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./currencies/convert.
func opConvertCurrency(p obj, v any) obj {
	c := asObject(v)
	x, prob := parseDec(str(c, "amount"))
	if prob != "" {
		return problem(prob)
	}
	rate, prob := parseDec(str(c, "rate"))
	if prob != "" {
		return problem(prob)
	}
	date := dateOf(p)
	if _, _, prob := inUse(str(c, "from"), date); prob != "" && prob != "no_minor_unit" {
		return problem(prob)
	}
	to, minor, prob := inUse(str(c, "to"), date)
	if prob != "" {
		return problem(prob)
	}
	product := new(big.Rat).Mul(x.r, rate.r)
	return obj{"amount": format(roundAt(product, minor, str(p, "mode")), minor), "currency": to.code}
}

// opAllocate: https://github.com/ZhijieGears/quantity/blob/main/contract/openapi.yaml paths./amounts/allocate and components.schemas.AllocateRequest.method.
func opAllocate(p obj, v any) obj {
	a := asObject(v)
	places, _ := integer(p, "places")
	total, prob := parseDec(str(a, "total"))
	if prob != "" {
		return problem(prob)
	}
	var weights []*big.Rat
	sum := new(big.Rat)
	for _, w := range asList(a["weights"]) {
		d, prob := parseDec(asText(w))
		if prob != "" {
			return problem(prob)
		}
		weights = append(weights, d.r)
		sum.Add(sum, d.r)
	}
	for _, w := range weights {
		if w.Sign() < 0 {
			return problem("negative_weight")
		}
	}
	if sum.Sign() == 0 {
		return problem("zero_weights")
	}
	unitsRat := new(big.Rat).Mul(new(big.Rat).Abs(total.r), pow10(places))
	if !unitsRat.IsInt() {
		return problem("total_not_on_places")
	}
	units := unitsRat.Num()
	exact := make([]*big.Rat, len(weights))
	for i, w := range weights {
		exact[i] = new(big.Rat).Quo(new(big.Rat).Mul(unitsRat, w), sum)
	}
	shares := make([]*big.Int, len(weights))
	switch str(p, "method") {
	case "largest_remainder", "in_order":
		left := new(big.Int).Set(units)
		for i, e := range exact {
			shares[i] = roundInt(e, "floor")
			left.Sub(left, shares[i])
		}
		order := make([]int, 0, len(weights))
		for i, w := range weights {
			if w.Sign() > 0 {
				order = append(order, i)
			}
		}
		if str(p, "method") == "largest_remainder" {
			rem := func(i int) *big.Rat { return new(big.Rat).Sub(exact[i], new(big.Rat).SetInt(shares[i])) }
			slices.SortStableFunc(order, func(i, j int) int { return rem(j).Cmp(rem(i)) })
		}
		for k := 0; left.Sign() > 0; k++ {
			shares[order[k]].Add(shares[order[k]], big.NewInt(1))
			left.Sub(left, big.NewInt(1))
		}
	case "to_last", "to_largest":
		mode := str(p, "mode")
		if mode == "" {
			mode = "half_up"
		}
		taker := -1
		for i, w := range weights {
			switch {
			case w.Sign() == 0:
			case str(p, "method") == "to_last", taker < 0 || w.Cmp(weights[taker]) > 0:
				taker = i
			}
		}
		left := new(big.Int).Set(units)
		for i, e := range exact {
			shares[i] = roundInt(e, mode)
			if i != taker {
				left.Sub(left, shares[i])
			}
		}
		shares[taker] = left
	}
	out := make([]any, len(shares))
	for i, s := range shares {
		if total.r.Sign() < 0 {
			s.Neg(s)
		}
		out[i] = format(s, places)
	}
	return obj{"shares": out}
}
