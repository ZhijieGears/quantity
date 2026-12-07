package main

import (
	"encoding/csv"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// period is one row of the provided ISO 4217 table: a code in use from validFrom (empty: before the table's
// history) up to validTo, the first day it no longer holds (empty: still holds). minorUnits is -1 for N.A.
type period struct {
	validFrom, validTo, code, numeric, name string
	minorUnits                              int
}

var iso4217 []period

// loadCurrencies reads the sample table tests/data/iso4217.csv the cases are written against (contract
// describeCurrencies: the project provides the table iso4217). Its header is
// valid_from,valid_to,code,numeric,minor_units,name.
func loadCurrencies(testsDir string) error {
	f, err := os.Open(filepath.Join(testsDir, "data", "iso4217.csv"))
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return err
	}
	for _, r := range rows[1:] {
		minor := -1
		if r[4] != "N.A." {
			if minor, err = strconv.Atoi(r[4]); err != nil {
				return err
			}
		}
		iso4217 = append(iso4217, period{validFrom: r[0], validTo: r[1], code: r[2], numeric: r[3], minorUnits: minor, name: r[5]})
	}
	return nil
}

// lookup finds the period of an alphabetic (any letter case) or numeric code on the date and its status
// (CurrencyResult.status): valid when the date is in a period; withdrawn when a period ended on or before the date
// (its last such period); not_yet_valid when every period starts after it (the first); unknown when the table
// never had the code.
func lookup(code, date string) (period, string) {
	key := strings.ToUpper(code)
	var last, first *period
	for i := range iso4217 {
		p := &iso4217[i]
		if p.code != key && p.numeric != key {
			continue
		}
		started := p.validFrom == "" || p.validFrom <= date
		ended := p.validTo != "" && p.validTo <= date
		switch {
		case started && !ended:
			return *p, "valid"
		case ended:
			if last == nil || p.validTo > last.validTo {
				last = p
			}
		default:
			if first == nil || p.validFrom < first.validFrom {
				first = p
			}
		}
	}
	switch {
	case last != nil:
		return *last, "withdrawn"
	case first != nil:
		return *first, "not_yet_valid"
	}
	return period{}, "unknown"
}

func requestDate(params obj) string {
	if d := str(params, "date"); d != "" {
		return d
	}
	return time.Now().UTC().Format(time.DateOnly) // CurrencyRequest.date: today (UTC) by default
}

// opDescribeCurrency is describeCurrencies: the fields of the period the status names; minor_units left out for
// N.A., valid_from and valid_to left out when the table has none (CurrencyResult).
func opDescribeCurrency(params obj, value any) obj {
	p, status := lookup(asText(value), requestDate(params))
	if status == "unknown" {
		return obj{"status": status}
	}
	r := obj{"status": status, "code": p.code, "numeric": p.numeric, "name": p.name}
	if p.minorUnits >= 0 {
		r["minor_units"] = p.minorUnits
	}
	if p.validFrom != "" {
		r["valid_from"] = p.validFrom
	}
	if p.validTo != "" {
		r["valid_to"] = p.validTo
	}
	return r
}

// inUse gives the period of a currency that must be in use on the date and have a minor unit when needMinor
// (ValueProblem: unknown_currency, currency_not_in_use, no_minor_unit).
func inUse(code, date string, needMinor bool) (period, string) {
	p, status := lookup(code, date)
	switch {
	case status == "unknown":
		return p, "unknown_currency"
	case status != "valid":
		return p, "currency_not_in_use"
	case needMinor && p.minorUnits < 0:
		return p, "no_minor_unit"
	}
	return p, ""
}

// opRoundAmount is roundAmounts: the amount rounded by the mode to the minor units its currency has on the date.
func opRoundAmount(params obj, value any) obj {
	v := asObject(value)
	amount, p := parseDecimal(asText(v["amount"]))
	if p != "" {
		return problem(p)
	}
	cur, p := inUse(asText(v["currency"]), requestDate(params), true)
	if p != "" {
		return problem(p)
	}
	return obj{"amount": format(roundTo(amount.value, pow10(-cur.minorUnits), str(params, "mode")), cur.minorUnits), "currency": cur.code}
}

// opConvertCurrency is convertCurrencies: amount times rate (units of the target for one unit of the source), the
// exact product rounded by the mode to the target's minor units on the date. Both currencies must be in use on the
// date; only the target needs a minor unit.
func opConvertCurrency(params obj, value any) obj {
	v := asObject(value)
	amount, p := parseDecimal(asText(v["amount"]))
	if p != "" {
		return problem(p)
	}
	rate, p := parseDecimal(asText(v["rate"]))
	if p != "" {
		return problem(p)
	}
	date := requestDate(params)
	if _, p := inUse(asText(v["from"]), date, false); p != "" {
		return problem(p)
	}
	to, p := inUse(asText(v["to"]), date, true)
	if p != "" {
		return problem(p)
	}
	product := new(big.Rat).Mul(amount.value, rate.value)
	return obj{"amount": format(roundTo(product, pow10(-to.minorUnits), str(params, "mode")), to.minorUnits), "currency": to.code}
}
