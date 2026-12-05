package measure

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	_ "github.com/ZhijieGears/quantity/gen"
)

func cases(file string) []map[string]any {
	b, err := os.ReadFile(filepath.Join("..", "tests", "cases", file))
	if err != nil {
		panic(err)
	}
	var f struct {
		Operation string           `json:"operation"`
		Cases     []map[string]any `json:"cases"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		panic(fmt.Errorf("%s: %w", file, err))
	}
	for _, c := range f.Cases {
		c["operation"] = f.Operation
	}
	return f.Cases
}

func Run(each func(c map[string]any), files ...string) {
	var all []map[string]any
	for _, f := range files {
		all = append(all, cases(f)...)
	}
	for range 100 {
		for _, c := range all {
			func() {
				defer func() { _ = recover() }()
				each(c)
			}()
		}
	}
	all = nil
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fmt.Printf("heap_bytes %d\n", m.HeapAlloc)
	runtime.KeepAlive(each)
}

func Param(c map[string]any, k string) any {
	p, _ := c["params"].(map[string]any)
	return p[k]
}

func Str(v any) string {
	s, _ := v.(string)
	return s
}

func Field(c map[string]any, k string) string {
	m, _ := c["value"].(map[string]any)
	return Str(m[k])
}
