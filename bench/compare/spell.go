package compare

import (
	"strconv"

	"github.com/divan/num2words"
	ntw "moul.io/number-to-words"

	"github.com/ZhijieGears/quantity/gen"

	"github.com/ZhijieGears/quantity/bench/tables"
)

func ownSpell(c map[string]any) string {
	req := &gen.SpellRequest{Locale: param(c, "locale", ""), Values: []gen.Decimal{gen.Decimal(str(c["value"]))}}
	if rs := param(c, "rule_set", ""); rs != "" {
		req.RuleSet = gen.NewOptString(rs)
	}
	r, err := tables.Spellout().Spell(req)
	if err != nil {
		return err.Error()
	}
	if p, ok := r[0].Problem.Get(); ok {
		return problem(string(p))
	}
	return r[0].Text.Value
}

func spelledInteger(c map[string]any) (int, bool) {
	switch param(c, "rule_set", "") {
	case "", "spellout-numbering", "spellout-cardinal", "spellout-cardinal-masculine":
	default:
		return 0, false
	}
	n, err := strconv.Atoi(str(c["value"]))
	return n, err == nil
}

func divanSpell(c map[string]any) string {
	n, ok := spelledInteger(c)
	if !ok {
		return unsupported
	}
	s, err := num2words.ConvertLang(n, param(c, "locale", ""))
	if err != nil {
		return unsupported
	}
	return s
}

var moulLocales = map[string]func(int) string{
	"en": ntw.IntegerToEnUs, "fr": ntw.IntegerToFrFr, "fr-BE": ntw.IntegerToFrBe, "de": ntw.IntegerToDeDe,
	"es": ntw.IntegerToEsEs, "it": ntw.IntegerToItIt, "pt-PT": ntw.IntegerToPtPt, "nl": ntw.IntegerToNlNl,
	"sv": ntw.IntegerToSvSe, "da": ntw.IntegerToDaDk, "tr": ntw.IntegerToTrTr, "ru": ntw.IntegerToRuRu,
	"pl": ntw.IntegerToPlPl, "ja": ntw.IntegerToJaJp, "id": ntw.IntegerToIDID, "hu": ntw.IntegerToHuHu,
}

func moulSpell(c map[string]any) string {
	n, ok := spelledInteger(c)
	f := moulLocales[param(c, "locale", "")]
	if !ok || f == nil {
		return unsupported
	}
	return f(n)
}
