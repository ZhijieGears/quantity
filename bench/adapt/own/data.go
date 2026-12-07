package own

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/quantity"
	"github.com/ZhijieGears/quantity/data"
	"github.com/ZhijieGears/quantity/ops"
)

// root is the repository, the directory above bench/ where gearbench (devkit v0.13.4) runs the commands of bench.
func root() string {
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

func built(table string) *datapack.Pack {
	src, err := os.OpenRoot(filepath.Join(root(), "data", table, "sources"))
	if err != nil {
		panic(err)
	}
	defer func() { _ = src.Close() }()
	meta, rows, err := data.Recipes()[table].Build(src, nil)
	if err != nil {
		panic(err)
	}
	meta.Name, meta.Snapshot = table, true
	return parsed(datapack.Build(meta, rows))
}

func parsed(b []byte, err error) *datapack.Pack {
	if err != nil {
		panic(err)
	}
	p, err := datapack.Parse(b)
	if err != nil {
		panic(err)
	}
	return p
}

var Currencies = sync.OnceValue(func() *ops.Currencies {
	m, err := datapack.ParseManifest(quantity.Manifest)
	if err != nil {
		panic(err)
	}
	f, err := os.Open(filepath.Join(root(), "tests", "data", "iso4217.csv"))
	if err != nil {
		panic(err)
	}
	defer func() { _ = f.Close() }()
	return ops.NewCurrencies(parsed(datapack.FromCSV(m.Provided[0], "test", f)))
})

var Units = sync.OnceValue(func() *ops.Units {
	u, err := ops.NewUnits(built("units"))
	if err != nil {
		panic(err)
	}
	return u
})

var Spellout = sync.OnceValue(func() *ops.Spellout { return ops.NewSpellout(built("spellout")) })
