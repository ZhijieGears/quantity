// Package num2words spells integers (spellNumbers) with divan/num2words v1.0.3: plain cardinals only.
package num2words

import (
	"github.com/divan/num2words"

	"github.com/ZhijieGears/quantity/bench/kit"
)

func Spell(in any) any {
	c := kit.Case(in)
	n, ok := kit.SpelledInteger(c)
	if !ok {
		return kit.Unsupported
	}
	s, err := num2words.ConvertLang(n, kit.Param(c, "locale"))
	if err != nil {
		return kit.Unsupported
	}
	return s
}
