// Package moul spells integers (spellNumbers) with moul.io/number-to-words v0.7.0: plain cardinals in the languages it
// has.
package moul

import (
	ntw "moul.io/number-to-words"

	"github.com/ZhijieGears/quantity/bench/kit"
)

var locales = map[string]func(int) string{
	"en": ntw.IntegerToEnUs, "fr": ntw.IntegerToFrFr, "fr-BE": ntw.IntegerToFrBe, "de": ntw.IntegerToDeDe,
	"es": ntw.IntegerToEsEs, "it": ntw.IntegerToItIt, "pt-PT": ntw.IntegerToPtPt, "nl": ntw.IntegerToNlNl,
	"sv": ntw.IntegerToSvSe, "da": ntw.IntegerToDaDk, "tr": ntw.IntegerToTrTr, "ru": ntw.IntegerToRuRu,
	"pl": ntw.IntegerToPlPl, "ja": ntw.IntegerToJaJp, "id": ntw.IntegerToIDID, "hu": ntw.IntegerToHuHu,
}

func Spell(in any) any {
	c := kit.Case(in)
	n, ok := kit.SpelledInteger(c)
	f := locales[kit.Param(c, "locale")]
	if !ok || f == nil {
		return kit.Unsupported
	}
	return f(n)
}
