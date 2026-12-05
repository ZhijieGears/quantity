package tables

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/quantity"
	"github.com/ZhijieGears/quantity/data"
	"github.com/ZhijieGears/quantity/ops"
)

func repo() string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "gear.yaml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			panic("no gear.yaml above the working directory")
		}
		dir = parent
	}
}

// Currencies is the own reader over the sample ISO 4217 table of the tests.
var Currencies = sync.OnceValue(func() *ops.Currencies {
	m, err := datapack.ParseManifest(quantity.Manifest)
	if err != nil {
		panic(err)
	}
	f, err := os.Open(filepath.Join(repo(), "tests", "data", "iso4217.csv"))
	if err != nil {
		panic(err)
	}
	defer func() { _ = f.Close() }()
	b, err := datapack.FromCSV(m.Provided[0], "test", f)
	if err != nil {
		panic(err)
	}
	p, err := datapack.Parse(b)
	if err != nil {
		panic(err)
	}
	return ops.NewCurrencies(p)
})

var Today = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)

func built(table, unit string) *datapack.Pack {
	root, err := os.OpenRoot(filepath.Join(repo(), "data", table, "sources"))
	if err != nil {
		panic(err)
	}
	defer func() { _ = root.Close() }()
	r, name := data.Recipes[table], table
	build := r.Build
	if unit != "" {
		build, name = r.Unit(unit).Build, table+"-"+unit
	}
	meta, rows, err := build(root, nil)
	if err != nil {
		panic(err)
	}
	meta.Name, meta.Snapshot = name, true
	b, err := datapack.Build(meta, rows)
	if err != nil {
		panic(err)
	}
	p, err := datapack.Parse(b)
	if err != nil {
		panic(err)
	}
	return p
}

var Units = sync.OnceValue(func() *ops.Units {
	u, err := ops.NewUnits(built("units", ""))
	if err != nil {
		panic(err)
	}
	return u
})

// Spellout reads each language's package on its first use, as the Gear does with the language units lazy (launchpad
// docs/platform/performance.md section 2).
var Spellout = sync.OnceValue(func() *ops.Spellout {
	langs := map[string]func() *ops.SpellPack{}
	for _, u := range data.Recipes["spellout"].Units {
		if l, ok := strings.CutPrefix(u, datapack.LangUnit); ok {
			langs[l] = sync.OnceValue(func() *ops.SpellPack { return ops.NewSpellPack(built("spellout", u)) })
		}
	}
	return ops.NewSpellout(ops.NewSpellPack(built("spellout", datapack.CommonUnit)), func(l string) (*ops.SpellPack, error) {
		if load, ok := langs[l]; ok {
			return load(), nil
		}
		return nil, nil
	})
})
