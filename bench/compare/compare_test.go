package compare

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ZhijieGears/devkit/go/bench"
)

var root = filepath.Join("..", "..")

func TestCorrectness(t *testing.T) {
	for _, p := range Parts {
		cases, echo, err := p.Cases(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range p.Candidates {
			passed := 0
			for _, k := range cases {
				if p.Passes(c, c.Input(k), k, echo) {
					passed++
				}
			}
			t.Logf("CASES\t%s\t%s\t%d/%d", p.Name, c.Name, passed, len(cases))
		}
	}
}

// TestTimedComeFirst keeps the candidates with a footprint program ahead of those without, so that bench.Part
// (devkit v0.13.4), which runs only the timed ones, names them by their indexes in bench/list.
func TestTimedComeFirst(t *testing.T) {
	for _, p := range Parts {
		for _, c := range p.Candidates[p.Timed():] {
			if c.Footprint != "" {
				t.Errorf("%s: %s has a footprint program but comes after a candidate without one", p.Name, c.Name)
			}
		}
	}
}

func BenchmarkParts(b *testing.B) {
	var names []string
	for _, n := range strings.Split(os.Getenv("PARTS"), "\n") {
		if n != "" {
			names = append(names, n)
		}
	}
	parts, err := Find(names)
	if err != nil {
		b.Fatal(err)
	}
	for _, p := range parts {
		cases, echo, err := p.Cases(root)
		if err != nil {
			b.Fatal(err)
		}
		cands := p.BenchCandidates(cases, echo)
		if len(cands) == 0 {
			continue
		}
		b.Run(p.Name, func(b *testing.B) { bench.Part(b, p.OwnIndex(), cands) })
	}
}
