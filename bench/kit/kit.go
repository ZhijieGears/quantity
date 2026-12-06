// Package kit reads the cases of tests/cases for the adapters of bench/adapt (launchpad docs/platform/gears.md
// section 2.3): every adapter answers a case as one string (the number, text, shares or "problem <code>"), and Want
// gives the string the case expects.
package kit

import (
	"encoding/json"
	"strings"
)

const Unsupported = "unsupported"

func Case(in any) map[string]any {
	c, _ := in.(map[string]any)
	return c
}

func Str(v any) string {
	s, _ := v.(string)
	return s
}

func Params(c map[string]any) map[string]any {
	p, _ := c["params"].(map[string]any)
	return p
}

func Param(c map[string]any, k string) string { return Str(Params(c)[k]) }

func Int(c map[string]any, k string) (int, bool) {
	n, ok := Params(c)[k].(json.Number)
	if !ok {
		return 0, false
	}
	i, err := n.Int64()
	return int(i), err == nil
}

func Value(c map[string]any) string { return Str(c["value"]) }

func Field(c map[string]any, k string) string {
	v, _ := c["value"].(map[string]any)
	return Str(v[k])
}

func Weights(c map[string]any) []string {
	v, _ := c["value"].(map[string]any)
	ws, _ := v["weights"].([]any)
	out := make([]string, len(ws))
	for i, w := range ws {
		out[i] = Str(w)
	}
	return out
}

func Problem(p string) string { return "problem " + p }

func Want(key string) func(c map[string]any) string {
	return func(c map[string]any) string {
		if p, ok := c["problem"]; ok {
			return Problem(Str(p))
		}
		if l, ok := c[key].([]any); ok {
			out := make([]string, len(l))
			for i, v := range l {
				out[i] = Str(v)
			}
			return strings.Join(out, " ")
		}
		return Str(c[key])
	}
}

func PositiveZero(s string) string {
	if strings.HasPrefix(s, "-") && strings.Trim(s, "-0.") == "" {
		return s[1:]
	}
	return s
}

func Pow10(n int) int64 {
	p := int64(1)
	for range n {
		p *= 10
	}
	return p
}
