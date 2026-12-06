package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"
	"github.com/ZhijieGears/gearkit/go/datapack/build"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/quantity"
	"github.com/ZhijieGears/quantity/data"
)

func main() {
	dir, err := installed()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bench.Load(func(lazy bool) (bench.Units, error) {
		c := gearkit.LoadModes()["eager"]
		if lazy {
			c = gearkit.LoadModes()["lazy"]
		}
		_, units, err := quantity.New(dir, c)
		return units, err
	})
}

// installed is a data directory with the released packages and the iso4217 table the project provides (gear.yaml
// provided; devkit v0.13.4 README, bench/load), built from the sample rows of the tests.
func installed() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "gears", "load", "quantity")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := datapack.Install(dir, quantity.Manifest); err != nil {
		return "", err
	}
	csv := filepath.Join("..", "tests", "data", "iso4217.csv")
	return dir, build.Run(quantity.Manifest, data.Recipes, []string{"csv", "iso4217", csv, dir}, io.Discard)
}
