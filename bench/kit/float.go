package kit

import "strconv"

func FloatAnswer(c map[string]any, v float64) string {
	if _, ok := Int(c, "significant"); ok {
		return Unsupported
	}
	if places, ok := Int(c, "places"); ok {
		return PositiveZero(strconv.FormatFloat(v, 'f', places, 64))
	}
	return PositiveZero(strconv.FormatFloat(v, 'f', -1, 64))
}

func SpelledInteger(c map[string]any) (int, bool) {
	switch Param(c, "rule_set") {
	case "", "spellout-numbering", "spellout-cardinal", "spellout-cardinal-masculine":
	default:
		return 0, false
	}
	n, err := strconv.Atoi(Value(c))
	return n, err == nil
}
