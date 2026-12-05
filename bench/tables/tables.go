package tables

import (
	"os"
	"path/filepath"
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

var Units = sync.OnceValue(func() *ops.Units {
	root, err := os.OpenRoot(filepath.Join(repo(), "data", "units", "sources"))
	if err != nil {
		panic(err)
	}
	defer func() { _ = root.Close() }()
	meta, rows, err := data.Recipes["units"].Build(root, nil)
	if err != nil {
		panic(err)
	}
	meta.Name, meta.Snapshot = "units", true
	b, err := datapack.Build(meta, rows)
	if err != nil {
		panic(err)
	}
	p, err := datapack.Parse(b)
	if err != nil {
		panic(err)
	}
	u, err := data.UnitsOf(p)
	if err != nil {
		panic(err)
	}
	return u
})
