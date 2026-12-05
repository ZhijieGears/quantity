package main

import (
	"fmt"
	"os"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/quantity"
)

var version = "dev"

func main() {
	h, err := quantity.Handler(quantity.New())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(gearkit.Main(gearkit.Gear{
		Name: "quantity", Version: version, Manifest: quantity.Manifest, Handler: h,
	}, os.Args[1:], os.Stdout, os.Stderr))
}
