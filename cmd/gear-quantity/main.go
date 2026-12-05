package main

import (
	"os"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/quantity"
)

var version = "dev"

func main() {
	os.Exit(gearkit.Main(gearkit.Gear{
		Name: "quantity", Version: version, Manifest: quantity.Manifest, Open: quantity.Open,
	}, os.Args[1:], os.Stdout, os.Stderr))
}
