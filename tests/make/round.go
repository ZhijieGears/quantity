package main

import "math/big"

// opRoundNumbers is roundNumbers of contract/openapi.yaml (quantity 0.2.0): the interval is increment, else
// significant, else places (default 0). With an increment the number is divided by it, the quotient rounded to an
// integer and multiplied back (GB/T 8170-2008 3.3, rounding to 0.5 and 0.2 units); the result has the places of the
// interval: places (at least 0), the increment's places as written, or those the significant digits reach.
func opRoundNumbers(params obj, value any) obj {
	mode := str(params, "mode")
	if inc, ok := params["increment"]; ok {
		d, p := parseDecimal(asText(inc))
		if p != "" || d.value.Sign() <= 0 {
			return problem("not_a_number") // RoundRequest.increment of contract quantity 0.2.0
		}
		x, p := parseDecimal(asText(value))
		if p != "" {
			return problem(p)
		}
		return obj{"number": format(roundTo(x.value, d.value, mode), d.places)}
	}
	x, p := parseDecimal(asText(value))
	if p != "" {
		return problem(p)
	}
	if sig, ok := integer(params, "significant"); ok {
		r, places := roundSignificant(x.value, sig, mode, max(0, x.places))
		return obj{"number": format(r, places)}
	}
	places, _ := integer(params, "places")
	return obj{"number": format(roundTo(x.value, pow10(-places), mode), places)}
}

// roundWritten writes an exact result at places or significant digits by the mode, or exactly when its decimal
// expansion ends, else at 34 significant digits (contract quantity 0.2.0, convertUnits). The bool is whether the
// written number is the exact value.
func roundWritten(x *big.Rat, params obj) (string, bool) {
	mode := str(params, "mode")
	if mode == "" {
		mode = "half_even"
	}
	var r *big.Rat
	var places int
	if p, ok := integer(params, "places"); ok {
		r, places = roundTo(x, pow10(-p), mode), p
	} else if sig, ok := integer(params, "significant"); ok {
		r, places = roundSignificant(x, sig, mode, 0)
	} else if p, ok := terminatingPlaces(x); ok {
		r, places = x, p
	} else {
		r, places = roundSignificant(x, 34, mode, 0)
	}
	return format(r, places), r.Cmp(x) == 0
}
