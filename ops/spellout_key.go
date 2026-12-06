package ops

func SpelloutKey(kind, locale, name string) string {
	if kind == "rules" || kind == "plural" {
		return kind + "/" + locale + "/" + name
	}
	return kind + "/" + locale
}
