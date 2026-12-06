package ops

import (
	"fmt"
	"slices"
	"sort"
	"testing"

	"github.com/ZhijieGears/gearkit/go/datapack"
)

func spelloutOf(t *testing.T, rows [][3]string) *Spellout {
	t.Helper()
	var rs []datapack.Row
	for _, r := range rows {
		rs = append(rs, datapack.Row{From: datapack.OpenFrom, To: datapack.OpenTo, Values: map[string]string{
			"key": SpelloutKey(r[0], r[1], ""), "kind": r[0], "locale": r[1], "name": r[2], "text": "",
		}})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].Values["key"] < rs[j].Values["key"] })
	b, err := datapack.Build(datapack.Meta{
		Name: "spellout", Snapshot: true, Columns: []string{"key", "kind", "locale", "name", "text"},
		Keys: map[string][]string{"key": {"key"}},
	}, rs)
	if err != nil {
		t.Fatal(err)
	}
	p, err := datapack.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return NewSpellout(p)
}

// TestLocaleChain follows the lookup of UTS #35 part 1 section 4.1
// (https://www.unicode.org/reports/tr35/tr35.html#Locale_Inheritance) over tags read by RFC 5646 section 2.2: a
// language is 2–8 letters (2.2.1), a region 2 letters or 3 digits (2.2.4); anything else after the language is
// neither and is left out.
func TestLocaleChain(t *testing.T) {
	s := spelloutOf(t, [][3]string{
		{"likely", "zh", "Hans"},
		{"likely", "zh-TW", "Hant"},
		{"parent", "zh-Hant", "root"},
		{"parent", "xa", "xb"},
		{"parent", "xb", "xa"},
	})
	for _, c := range []struct {
		tag  string
		want []string
	}{
		{"en", []string{"en", "root"}},
		{"en-419", []string{"en-419", "en", "root"}},
		{"en-12", []string{"en", "root"}},
		{"zh-yue", []string{"zh", "root"}},
		{"zh-TW", []string{"zh-Hant-TW", "zh-Hant", "root"}},
		{"abcdefgh", []string{"abcdefgh", "root"}},
		{"abcdefghi", nil},
		{"a", nil},
		{"12", nil},
		{"12-US", nil},
		// A cycle in the parent locales ends after 8 locales; cldr-json 48.0.0 has none
		// (https://github.com/unicode-org/cldr-json/tree/48.0.0).
		{"xa", []string{"xa", "xb", "xa", "xb", "xa", "xb", "xa", "xb"}},
	} {
		if got := s.chain(c.tag); !slices.Equal(got, c.want) {
			t.Errorf("chain(%q) = %q, want %q", c.tag, got, c.want)
		}
	}
}

func TestLocaleCache(t *testing.T) {
	s := spelloutOf(t, nil)
	if _, err := s.locale("en"); err != nil {
		t.Fatal(err)
	}
	if len(s.locales) != 1 {
		t.Fatalf("%d locales kept after one, want 1", len(s.locales))
	}
	for i := range localeCacheSize + 1 {
		if _, err := s.locale(fmt.Sprintf("en-x-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.locales) != localeCacheSize {
		t.Errorf("%d locales kept, want at most %d", len(s.locales), localeCacheSize)
	}
}
