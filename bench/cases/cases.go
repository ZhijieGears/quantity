package cases

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ZhijieGears/quantity/internal/casejson"
)

type Source struct {
	File     string
	Select   func(c map[string]any) bool
	Generate func() []map[string]any
}

// Sources gives each part its cases (launchpad docs/platform/gears.md section 2.3): the allocation part only the
// in_order cases, the one method the libraries have, and the Chinese part its four operations, each case marked with
// its operation.
var Sources = map[string]Source{
	"数值修约":        {File: "round-numbers.json"},
	"单位换算":        {File: "convert-units.json"},
	"带单位的计算":      {File: "calculate-quantities.json"},
	"数字的读法":       {File: "spell-numbers.json"},
	"按比例分摊":       {File: "allocate-amounts.json", Select: inOrder},
	"按币种的小数位舍入":   {File: "round-amounts.json"},
	"按汇率换算":       {File: "convert-currencies.json"},
	"中文大写金额与票据日期": {Generate: chinese},
}

func inOrder(c map[string]any) bool {
	p, _ := c["params"].(map[string]any)
	return p["method"] == "in_order"
}

func Of(part string) (Source, error) {
	s, ok := Sources[part]
	if !ok {
		return Source{}, fmt.Errorf("no case source for part %q in bench/cases", part)
	}
	return s, nil
}

func (s Source) Read(part, root string) ([]map[string]any, []string, error) {
	var out []map[string]any
	var echo []string
	if s.File != "" {
		b, err := os.ReadFile(filepath.Join(root, "tests", "cases", s.File))
		if err != nil {
			return nil, nil, err
		}
		var f struct {
			Echo  []string         `json:"echo"`
			Cases []map[string]any `json:"cases"`
		}
		if err := casejson.Decode(b, &f); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", s.File, err)
		}
		echo = f.Echo
		for _, c := range f.Cases {
			if s.Select == nil || s.Select(c) {
				out = append(out, c)
			}
		}
	}
	if s.Generate != nil {
		out = append(out, s.Generate()...)
	}
	if len(out) == 0 {
		return nil, nil, fmt.Errorf("%s: no cases selected from the file %q and none generated", part, s.File)
	}
	return out, echo, nil
}

func chinese() []map[string]any {
	var out []map[string]any
	for _, f := range []struct{ file, op string }{
		{"write-chinese-amounts.json", "writeChineseAmounts"},
		{"read-chinese-amounts.json", "readChineseAmounts"},
		{"write-chinese-dates.json", "writeChineseDates"},
		{"read-chinese-dates.json", "readChineseDates"},
	} {
		b, err := os.ReadFile(filepath.Join("..", "..", "tests", "cases", f.file))
		if err != nil {
			panic(err)
		}
		var c struct {
			Cases []map[string]any `json:"cases"`
		}
		if err := casejson.Decode(b, &c); err != nil {
			panic(fmt.Errorf("%s: %w", f.file, err))
		}
		for _, k := range c.Cases {
			k["operation"] = f.op
			out = append(out, k)
		}
	}
	return out
}
