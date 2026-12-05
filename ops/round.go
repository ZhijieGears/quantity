package ops

import "github.com/ZhijieGears/quantity/gen"

const (
	ProblemNotANumber        gen.ValueProblem = "not_a_number"
	ProblemOutOfRange        gen.ValueProblem = "out_of_range"
	ProblemNegativeWeight    gen.ValueProblem = "negative_weight"
	ProblemZeroWeights       gen.ValueProblem = "zero_weights"
	ProblemTotalNotOnPlaces  gen.ValueProblem = "total_not_on_places"
	ProblemUnknownCurrency   gen.ValueProblem = "unknown_currency"
	ProblemCurrencyNotInUse  gen.ValueProblem = "currency_not_in_use"
	ProblemNoMinorUnit       gen.ValueProblem = "no_minor_unit"
	ProblemUnknownUnit       gen.ValueProblem = "unknown_unit"
	ProblemIncompatibleUnits gen.ValueProblem = "incompatible_units"
	ProblemUnsupportedUnit   gen.ValueProblem = "unsupported_unit"
	ProblemOffsetUnit        gen.ValueProblem = "offset_unit"
	ProblemNotAnExpression   gen.ValueProblem = "not_an_expression"
	ProblemDivisionByZero    gen.ValueProblem = "division_by_zero"
	ProblemUnsupportedLocale gen.ValueProblem = "unsupported_locale"
	ProblemUnknownRuleSet    gen.ValueProblem = "unknown_rule_set"
	ProblemNotRecognized     gen.ValueProblem = "not_recognized"
	ProblemTooManyPlaces     gen.ValueProblem = "too_many_places"
)

var Problems = []gen.ValueProblem{
	ProblemNotANumber, ProblemOutOfRange, ProblemNegativeWeight, ProblemZeroWeights, ProblemTotalNotOnPlaces,
	ProblemUnknownCurrency, ProblemCurrencyNotInUse, ProblemNoMinorUnit, ProblemUnknownUnit, ProblemIncompatibleUnits,
	ProblemUnsupportedUnit, ProblemOffsetUnit, ProblemNotAnExpression, ProblemDivisionByZero,
	ProblemUnsupportedLocale, ProblemUnknownRuleSet, ProblemNotRecognized, ProblemTooManyPlaces,
}

type Rounding struct {
	Mode             gen.RoundingMode
	Places           int
	Significant      int
	Increment        *Decimal
	IncrementProblem gen.ValueProblem
}

func NewRounding(req *gen.RoundRequest) Rounding {
	r := Rounding{Mode: req.Mode, Places: req.Places.Or(0), Significant: req.Significant.Or(0)}
	if s, ok := req.Increment.Get(); ok {
		inc, p := ParseDecimal(s)
		switch {
		case p != "":
			r.IncrementProblem = p
		case inc.Sign() <= 0:
			r.IncrementProblem = ProblemNotANumber
		default:
			r.Increment = &inc
		}
	}
	return r
}

func problemResult(p gen.ValueProblem) gen.NumberResult {
	return gen.NumberResult{Problem: gen.NewOptValueProblem(p)}
}

func (r Rounding) Round(v string) gen.NumberResult {
	if r.IncrementProblem != "" {
		return problemResult(r.IncrementProblem)
	}
	if r.Increment != nil {
		d, p := ParseDecimal(v)
		if p != "" {
			return problemResult(p)
		}
		out := d.RoundTo(r.Increment, r.Mode)
		return gen.NumberResult{Number: gen.NewOptString(out.String())}
	}
	var buf [32]byte
	n, p := parseNumber(v, buf[:0])
	if p != "" {
		return problemResult(p)
	}
	if r.Significant > 0 {
		n = n.roundSignificant(r.Significant, r.Mode)
	} else {
		n = n.roundAt(-r.Places, r.Mode)
	}
	return gen.NumberResult{Number: gen.NewOptString(n.String())}
}
