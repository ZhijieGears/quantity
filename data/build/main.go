package main

import (
	"github.com/ZhijieGears/gearkit/go/datapack/build"

	"github.com/ZhijieGears/quantity"
	"github.com/ZhijieGears/quantity/data"
)

func main() { build.Main(quantity.Manifest, data.Recipes) }
