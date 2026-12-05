package compare

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

type caseFile struct {
	Operation string           `json:"operation"`
	Cases     []map[string]any `json:"cases"`
}

func load(tb testing.TB, p Part) []map[string]any {
	tb.Helper()
	var out []map[string]any
	for _, file := range p.Files {
		b, err := os.ReadFile(filepath.Join("..", "..", "tests", "cases", file))
		if err != nil {
			tb.Fatal(err)
		}
		var f caseFile
		if err := json.Unmarshal(b, &f); err != nil {
			tb.Fatal(err)
		}
		for _, c := range f.Cases {
			if p.Cases(c) {
				c["operation"] = f.Operation
				out = append(out, c)
			}
		}
	}
	if len(out) == 0 {
		tb.Fatalf("%s: no cases", p.Name)
	}
	return out
}

func safe(f func(map[string]any) string, c map[string]any) (out string) {
	defer func() {
		if recover() != nil {
			out = "\x00panic"
		}
	}()
	return f(c)
}

func TestCorrectness(t *testing.T) {
	for _, p := range Parts {
		cases := load(t, p)
		for _, c := range p.Candidates {
			var wrong []string
			for _, k := range cases {
				if got, want := safe(c.Run, k), p.Want(k); got != want {
					b, _ := json.Marshal(k)
					wrong = append(wrong, fmt.Sprintf("%s: %s", b, got))
				}
			}
			t.Logf("CASES\t%s\t%s\t%d/%d\twrong %q", p.Name, c.Name, len(cases)-len(wrong), len(cases), wrong)
		}
	}
}

func cpuTime() time.Duration {
	var u syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &u)
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

func BenchmarkQuantity(b *testing.B) {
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
		b.Run(BenchPart(p.Name), func(b *testing.B) { benchPart(b, p, load(b, p)) })
	}
}

func benchPart(b *testing.B, p Part, cases []map[string]any) {
	own := slices.IndexFunc(p.Candidates, func(c Candidate) bool { return c.Name == Own })
	for ci, c := range p.Candidates {
		b.Run(fmt.Sprintf("c%d", ci), func(b *testing.B) { values(b, c.Run, cases) })
	}
	for k, c := range p.Candidates {
		if !c.Same || own < 0 {
			continue
		}
		var passed []map[string]any
		for _, x := range cases {
			if safe(c.Run, x) == p.Want(x) {
				passed = append(passed, x)
			}
		}
		if len(passed) == 0 || len(passed) == len(cases) {
			continue
		}
		for _, i := range []int{own, k} {
			b.Run(fmt.Sprintf("c%don%d", i, k), func(b *testing.B) { values(b, p.Candidates[i].Run, passed) })
		}
	}
}

func values(b *testing.B, run func(map[string]any) string, cases []map[string]any) {
	for _, k := range cases {
		safe(run, k)
	}
	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)
	cpu0, wall0 := cpuTime(), time.Now()
	n := 0
	for b.Loop() {
		for _, k := range cases {
			safe(run, k)
		}
		n += len(cases)
	}
	wall, cpu := time.Since(wall0), cpuTime()-cpu0
	runtime.ReadMemStats(&m1)
	b.ReportMetric(0, "ns/op")
	b.ReportMetric(float64(wall.Nanoseconds())/float64(n), "ns/value")
	b.ReportMetric(float64(cpu.Nanoseconds())/float64(n), "cpu-ns/value")
	b.ReportMetric(float64(m1.TotalAlloc-m0.TotalAlloc)/float64(n), "B/value")
	b.ReportMetric(float64(m1.Mallocs-m0.Mallocs)/float64(n), "allocs/value")
}
