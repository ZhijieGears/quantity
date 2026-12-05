package data

import "github.com/ZhijieGears/gearkit/go/datapack/build"

var Recipes = map[string]build.Recipe{
	"units":    unitsPackage,
	"spellout": spelloutPackage,
}
