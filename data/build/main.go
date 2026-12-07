// Command build fetches, builds, lists and releases the Gear's data packages and raw files (gearkit
// datapack/build): go run ./data/build from the repository root.
package main

import (
	"github.com/ZhijieGears/gearkit/go/datapack/build"

	"github.com/ZhijieGears/quantity"
	"github.com/ZhijieGears/quantity/data"
)

func main() { build.Main(quantity.Manifest, data.Recipes()) }
