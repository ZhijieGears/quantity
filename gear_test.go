package quantity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack/build"
	"go.yaml.in/yaml/v4"

	"github.com/ZhijieGears/quantity/data"
	"github.com/ZhijieGears/quantity/internal/buildcache"
	"github.com/ZhijieGears/quantity/internal/casejson"
)

// builtData holds the data packages built from their archived sources and the currency table built from the sample
// tests/data/iso4217.csv, once per change of what the build reads (internal/buildcache); the built packages are the
// ones gear.yaml lists (TestPackagesAreTheReleasedOnes), so the tests run on them before a new data version is
// released (launchpad docs/platform/gears.md section 3.3).
var builtData string

// dataInputs are what the build reads: the recipes and archived sources in data/, the sample currency table, the
// manifest and the module's versions. Of ops it takes only the row keys (ops/spellout_key.go); the rule parsers it
// calls check the rows and write nothing, so a change in the rest of ops/ (each mutant of gearcheck -mutate, launchpad
// docs/platform/gears.md section 2.4) reuses the built packages.
var dataInputs = []string{"data", "ops/spellout_key.go", "tests/data", "gear.yaml", "go.mod", "go.sum"}

var packages = []string{"units", "spellout"}

func TestMain(m *testing.M) {
	os.Exit(func() int {
		var err error
		builtData, err = buildcache.Dir(".", "data", dataInputs, func(dir string) error {
			csv := []string{"csv", "iso4217", filepath.Join("tests", "data", "iso4217.csv"), dir}
			if err := build.Run(Manifest, data.Recipes(), csv, io.Discard); err != nil {
				return err
			}
			for _, name := range packages {
				args := []string{"build", name, filepath.Join("data", name, "sources"), dir}
				if err := build.Run(Manifest, data.Recipes(), args, io.Discard); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			panic(err)
		}
		return m.Run()
	}())
}

func dataDir(t *testing.T) string {
	t.Helper()
	return builtData
}

func TestPackagesAreTheReleasedOnes(t *testing.T) {
	for _, name := range packages {
		if err := build.Run(Manifest, data.Recipes(), []string{"release", name, builtData}, io.Discard); err != nil {
			t.Error(err)
		}
	}
}

func serverWith(t *testing.T, dir string, c gearkit.Config) *httptest.Server {
	t.Helper()
	h, err := Open(dir, c)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(gearkit.Mux(gearkit.Gear{Name: "quantity", Version: "test", Manifest: Manifest, Handler: h},
		false, slog.New(slog.NewJSONHandler(io.Discard, nil))))
	t.Cleanup(s.Close)
	return s
}

func paths(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("contract", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	path := ""
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "  /") && strings.HasSuffix(line, ":") {
			path = strings.TrimSuffix(strings.TrimSpace(line), ":")
		} else if id, ok := strings.CutPrefix(strings.TrimSpace(line), "operationId: "); ok {
			out[id] = path
		}
	}
	return out
}

var batch = map[string]struct {
	field string
	item  []string
}{
	"roundNumbers":        {"values", []string{"value"}},
	"allocateAmounts":     {"values", []string{"value"}},
	"describeCurrencies":  {"values", []string{"value"}},
	"roundAmounts":        {"values", []string{"value"}},
	"convertCurrencies":   {"values", []string{"value"}},
	"convertUnits":        {"values", []string{"value"}},
	"calculateQuantities": {"values", []string{"value"}},
	"spellNumbers":        {"values", []string{"value"}},
	"readNumbers":         {"values", []string{"value"}},
	"describeSpellout":    {"values", []string{"value"}},
	"writeChineseAmounts": {"values", []string{"value"}},
	"readChineseAmounts":  {"values", []string{"value"}},
	"writeChineseDates":   {"values", []string{"value"}},
	"readChineseDates":    {"values", []string{"value"}},
}

func item(c map[string]any, keys []string) any {
	if len(keys) == 1 && !strings.Contains(keys[0], ":") {
		return c[keys[0]]
	}
	m := map[string]any{}
	for _, k := range keys {
		from, to, ok := strings.Cut(k, ":")
		if !ok {
			to = from
		}
		m[to] = c[from]
	}
	return m
}

func TestItemTakesTheBatchFields(t *testing.T) {
	c := map[string]any{"a": 1.0, "a_text": "x", "b": true, "params": map[string]any{}}
	for _, k := range []struct {
		keys []string
		want any
	}{
		{[]string{"a"}, 1.0},
		{[]string{"a_text:a"}, map[string]any{"a": "x"}},
		{[]string{"a_text:a", "b"}, map[string]any{"a": "x", "b": true}},
	} {
		if got := item(c, k.keys); !reflect.DeepEqual(got, k.want) {
			t.Errorf("item(%v) = %v, want %v", k.keys, got, k.want)
		}
	}
}

func TestCaseFilesKeepNumberText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "op.json")
	if err := os.WriteFile(path, []byte(`{"operation": "op", "cases": [{"a": 1.10, "b": "1.10"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f := readCases(t, path)
	if want := []map[string]any{{"a": json.Number("1.10"), "b": "1.10"}}; f.Operation != "op" || !reflect.DeepEqual(f.Cases, want) {
		t.Errorf("got %#v", f)
	}
}

type caseFile struct {
	Operation string           `json:"operation"`
	Echo      []string         `json:"echo"`
	Cases     []map[string]any `json:"cases"`
}

func readCases(t *testing.T, path string) caseFile {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f caseFile
	if err := casejson.Decode(raw, &f); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return f
}

func post(url string, body any) (int, string, []byte, error) {
	b, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		return 0, "", nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), out, err
}

func TestManifestListsEveryOperation(t *testing.T) {
	if !strings.Contains(string(Manifest), "name: quantity\n") {
		t.Fatalf("manifest: %s", Manifest)
	}
	for op := range paths(t) {
		if !strings.Contains(string(Manifest), "  "+op+":") {
			t.Errorf("gear.yaml does not list %s", op)
		}
	}
}

func TestServes(t *testing.T) {
	dir := dataDir(t)
	if len(paths(t)) == 0 {
		if _, err := Open(dir, gearkit.Config{}); err == nil {
			t.Fatal("the Gear starts without any operation in its contract")
		}
		return
	}
	s := serverWith(t, dir, gearkit.Config{})
	resp, err := http.Get(s.URL + "/manifest")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if b, _ := io.ReadAll(resp.Body); !bytes.Equal(b, Manifest) {
		t.Errorf("manifest: %s", b)
	}
	code, _, body, err := post(s.URL+"/nope", map[string]any{})
	if err != nil || code != http.StatusNotFound || !strings.Contains(string(body), gearkit.CodeNotFound) {
		t.Errorf("unknown path: %d %s %v", code, body, err)
	}
}

func caseFiles(t *testing.T) (map[string]string, []string) {
	t.Helper()
	paths := paths(t)
	files, _ := filepath.Glob(filepath.Join("tests", "cases", "*.json"))
	if len(files) != len(paths) {
		t.Fatalf("%d case files for %d operations", len(files), len(paths))
	}
	return paths, files
}

// Every case runs with every unit loaded at start-up, the default (launchpad docs/platform/performance.md section 2).
func TestCasesOverHTTP(t *testing.T) {
	paths, files := caseFiles(t)
	if len(files) == 0 {
		return
	}
	s := serverWith(t, dataDir(t), gearkit.Config{})
	for _, path := range files {
		for _, p := range caseProblems(s, paths, readCases(t, path), limits(t, paths)) {
			t.Error(p)
		}
	}
}

// unitCase names, for every load unit New registers, one case that uses it: the file in tests/cases and the case's
// note (launchpad docs/platform/performance.md section 2: one case per unit).
var unitCase = map[string]struct{ file, note string }{
	"iso4217":  {"describe-currencies.json", "ISO 4217 list one: EUR"},
	"units":    {"convert-units.json", "NIST SP 811 B.9: foot to meter, 0.3048 (exact)"},
	"spellout": {"spell-numbers.json", "af 0 in spellout-numbering"},
	"decimal":  {"round-numbers.json", "30 significant digits"},
	"chinese":  {"read-chinese-dates.json", "2026-01-01"},
}

// In the lazy mode each unit loads on its first use, and several requests using it first at once are safe
// (launchpad docs/platform/performance.md section 2); gearcheck -race runs this under the race detector in CI.
func TestLazyUnitsLoadOnFirstUse(t *testing.T) {
	paths, _ := caseFiles(t)
	dir := dataDir(t)
	lazy := gearkit.LoadModes()["lazy"]
	_, units, err := New(dir, lazy)
	if len(paths) == 0 {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range units.Names() {
		if _, ok := unitCase[u]; !ok {
			t.Errorf("load unit %s has no case in unitCase", u)
		}
	}
	for u, c := range unitCase {
		if !slices.Contains(units.Names(), u) {
			t.Errorf("unitCase names %s, which is not a load unit", u)
			continue
		}
		f := readCases(t, filepath.Join("tests", "cases", c.file))
		f.Cases = slices.DeleteFunc(f.Cases, func(k map[string]any) bool { return k["note"] != c.note })
		if len(f.Cases) == 0 {
			t.Errorf("unit %s: no case noted %q in %s", u, c.note, c.file)
			continue
		}
		lim := limits(t, paths)
		t.Run(u, func(t *testing.T) {
			for _, p := range caseProblems(serverWith(t, dir, lazy), paths, f, lim) {
				t.Error(p)
			}
			s := serverWith(t, dir, lazy)
			var wg sync.WaitGroup
			problems := make([][]string, 8)
			for i := range problems {
				wg.Go(func() { problems[i] = caseProblems(s, paths, f, lim) })
			}
			wg.Wait()
			for _, p := range slices.Concat(problems...) {
				t.Error("concurrent first use: " + p)
			}
		})
	}
}

func limits(t *testing.T, paths map[string]string) map[string]int {
	t.Helper()
	out := map[string]int{}
	for op, path := range paths {
		if in := batch[op]; in.field != "" {
			out[op] = maxItems(t, path, in.field)
		}
	}
	return out
}

func caseProblems(s *httptest.Server, paths map[string]string, f caseFile, limits map[string]int) []string {
	in, ok := batch[f.Operation]
	if !ok {
		return []string{fmt.Sprintf("no batch field for %s", f.Operation)}
	}
	if in.field == "" {
		var out []string
		for _, c := range f.Cases {
			code, _, body, err := post(s.URL+paths[f.Operation], c["request"])
			var got map[string]any
			if err != nil || code != http.StatusOK || casejson.Decode(body, &got) != nil {
				out = append(out, fmt.Sprintf("%s: status %d %s %v", f.Operation, code, body, err))
				continue
			}
			if !casejson.Matches(got, c, nil, f.Echo) {
				out = append(out, fmt.Sprintf("%s %v:\n got  %v\n want %v", f.Operation, c["note"], got, casejson.Expected(c, nil, f.Echo)))
			}
		}
		return out
	}
	batches := map[string][]map[string]any{}
	var order []string
	for _, c := range f.Cases {
		key, _ := json.Marshal(c["params"])
		if _, ok := batches[string(key)]; !ok {
			order = append(order, string(key))
		}
		batches[string(key)] = append(batches[string(key)], c)
	}
	var out []string
	for _, key := range order {
		for cases := range slices.Chunk(batches[key], limits[f.Operation]) {
			out = append(out, batchProblems(s, paths[f.Operation], f, key, in.field, in.item, cases)...)
		}
	}
	return out
}

func batchProblems(s *httptest.Server, path string, f caseFile, key, field string, keys []string, cases []map[string]any) []string {
	req := map[string]any{}
	if p, ok := cases[0]["params"].(map[string]any); ok {
		maps.Copy(req, p)
	}
	items := []any{}
	for _, c := range cases {
		items = append(items, item(c, keys))
	}
	req[field] = items
	code, _, body, err := post(s.URL+path, req)
	if err != nil || code != http.StatusOK {
		return []string{fmt.Sprintf("%s: status %d %s %v", f.Operation, code, body, err)}
	}
	var got struct{ Results []map[string]any }
	if err := casejson.Decode(body, &got); err != nil {
		return []string{fmt.Sprintf("%s: %v", f.Operation, err)}
	}
	if len(got.Results) != len(cases) {
		return []string{fmt.Sprintf("%s %s: %d results for %d cases", f.Operation, key, len(got.Results), len(cases))}
	}
	var out []string
	for i, c := range cases {
		if !casejson.Matches(got.Results[i], c, keys, f.Echo) {
			out = append(out, fmt.Sprintf("%s %v %v %v:\n got  %v\n want %v", f.Operation, c["note"], item(c, keys), c["params"], got.Results[i], casejson.Expected(c, keys, f.Echo)))
		}
	}
	return out
}

// Each case says where its expected values come from (launchpad docs/platform/gears.md section 2.4): source is an
// https URL of the outside source, or reference when the reference implementation in tests/make or the vectors
// in tests/sources gave them. Fields the implementation echoes are listed in the file's echo and not compared.
func TestCaseSources(t *testing.T) {
	_, files := caseFiles(t)
	_, errMake := os.Stat(filepath.Join("tests", "make"))
	_, errSources := os.Stat(filepath.Join("tests", "sources"))
	for _, path := range files {
		f := readCases(t, path)
		for i, c := range f.Cases {
			switch src, _ := c["source"].(string); {
			case strings.HasPrefix(src, "https://"):
			case src == "reference" && (errMake == nil || errSources == nil):
			case src == "reference":
				t.Errorf("%s case %d (%v): source reference, but there is no tests/make or tests/sources", path, i, c["note"])
			default:
				t.Errorf("%s case %d (%v): source %q is neither an https URL nor reference", path, i, c["note"], c["source"])
			}
		}
	}
}

// A generator in tests/make writes the case files it makes into the directory it is given, under the names they
// have in tests/; they must equal the committed ones. It never calls the implementation under test (launchpad
// docs/platform/gears.md section 2.4), which would write the implementation's output back as expected values.
func TestGeneratedCasesAreCurrent(t *testing.T) {
	if _, err := os.Stat(filepath.Join("tests", "make")); os.IsNotExist(err) {
		return
	}
	deps, err := exec.Command("go", "list", "-deps", "-test=false", "./tests/make").Output()
	if err != nil {
		t.Fatalf("go list ./tests/make: %v", err)
	}
	const module = "github.com/ZhijieGears/quantity"
	for _, d := range strings.Fields(string(deps)) {
		if d == module || (strings.HasPrefix(d, module+"/") && !strings.HasPrefix(d, module+"/tests/make") && d != module+"/internal/casejson") {
			t.Errorf("tests/make imports %s: generators do not call the implementation under test", d)
		}
	}
	out := t.TempDir()
	if b, err := exec.Command("go", "run", "./tests/make", out).CombinedOutput(); err != nil {
		t.Fatalf("go run ./tests/make: %v\n%s", err, b)
	}
	made := 0
	err = filepath.WalkDir(out, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(out, path)
		made++
		want, err := os.ReadFile(filepath.Join("tests", rel))
		got, _ := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("tests/%s differs from what tests/make writes (%v): run go run ./tests/make tests and commit", rel, err)
		}
		return nil
	})
	if err != nil || made == 0 {
		t.Errorf("tests/make wrote no files: %v", err)
	}
}

func maxItems(t *testing.T, path, field string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("contract", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	at := func(v any, keys ...string) any {
		for _, k := range keys {
			m, _ := v.(map[string]any)
			v = m[k]
			if r, _ := v.(map[string]any); r != nil {
				if ref, ok := r["$ref"].(string); ok {
					v = doc
					for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
						m, _ := v.(map[string]any)
						v = m[part]
					}
				}
			}
		}
		return v
	}
	n, ok := at(doc, "paths", path, "post", "requestBody", "content", "application/json", "schema", "properties", field, "maxItems").(int)
	if !ok {
		return math.MaxInt
	}
	return n
}

var rejected = []struct {
	name, path string
	body       any
}{
	{"no values", "/numbers/round", map[string]any{"mode": "half_even"}},
	{"empty batch", "/numbers/round", map[string]any{"mode": "half_even", "values": []string{}}},
	{"too many", "/numbers/round", map[string]any{"mode": "half_even", "values": make([]string, 1001)}},
	{"no mode", "/numbers/round", map[string]any{"values": []string{"1"}}},
	{"unknown mode", "/numbers/round", map[string]any{"mode": "half_odd", "values": []string{"1"}}},
	{"places too far", "/numbers/round", map[string]any{"mode": "half_even", "places": 1001, "values": []string{"1"}}},
	{"no significant digit", "/numbers/round", map[string]any{"mode": "half_even", "significant": 0, "values": []string{"1"}}},
	{"number as JSON number", "/numbers/round", map[string]any{"mode": "half_even", "values": []any{1.5}}},
	{"not json", "/numbers/round", "{"},
	{"no method", "/amounts/allocate", map[string]any{"places": 2, "values": []any{map[string]any{"total": "1", "weights": []string{"1"}}}}},
	{"no places", "/amounts/allocate", map[string]any{"method": "in_order", "values": []any{map[string]any{"total": "1", "weights": []string{"1"}}}}},
	{"no weights", "/amounts/allocate", map[string]any{"method": "in_order", "places": 2, "values": []any{map[string]any{"total": "1", "weights": []string{}}}}},
	{"bad date", "/currencies/describe", map[string]any{"date": "5/12/2026", "values": []string{"EUR"}}},
	{"no rate", "/currencies/convert", map[string]any{"mode": "half_up", "values": []any{map[string]any{"amount": "1", "from": "EUR", "to": "USD"}}}},
	{"no locale", "/numbers/spell", map[string]any{"values": []string{"1"}}},
	{"no locale to read", "/numbers/read", map[string]any{"values": []string{"one"}}},
	{"not a date", "/dates/chinese", map[string]any{"values": []string{"2026-13-01"}}},
	{"no target unit", "/units/convert", map[string]any{"values": []any{map[string]any{"number": "1", "unit": "meter"}}}},
	{"no unit", "/units/convert", map[string]any{"to": "foot", "values": []any{map[string]any{"number": "1"}}}},
	{"expression too long", "/units/calculate", map[string]any{"values": []string{strings.Repeat("1+", 2049)}}},
	{"no currency", "/currencies/round", map[string]any{"mode": "half_up", "values": []any{map[string]any{"amount": "1"}}}},
}

func TestRejectedRequests(t *testing.T) {
	server := sync.OnceValue(func() *httptest.Server { return serverWith(t, dataDir(t), gearkit.Config{}) })
	for _, c := range rejected {
		code, ct, body, err := post(server().URL+c.path, c.body)
		var p map[string]any
		_ = json.Unmarshal(body, &p)
		if err != nil || code != http.StatusBadRequest || ct != "application/problem+json" || p["code"] != gearkit.CodeInvalidRequest || p["retryable"] != false {
			t.Errorf("%s: %d %s %s", c.name, code, ct, body)
		}
	}
}

// TestOperationsWithoutTheirData: an operation whose data package is not installed answers gear.data_missing, the
// others work (launchpad docs/platform/gears.md section 3.3).
func TestOperationsWithoutTheirData(t *testing.T) {
	s := serverWith(t, t.TempDir(), gearkit.Config{})
	amount := map[string]any{"amount": "1", "currency": "EUR"}
	for path, req := range map[string]any{
		"/currencies/describe":      map[string]any{"values": []string{"EUR"}},
		"/currencies/round":         map[string]any{"mode": "half_up", "values": []any{amount}},
		"/units/convert":            map[string]any{"to": "foot", "values": []any{map[string]any{"number": "1", "unit": "meter"}}},
		"/units/calculate":          map[string]any{"values": []string{"1 + 1"}},
		"/numbers/spell":            map[string]any{"locale": "en", "values": []string{"1"}},
		"/numbers/read":             map[string]any{"locale": "en", "values": []string{"one"}},
		"/numbers/spellout-locales": map[string]any{"values": []string{"en"}},
		"/currencies/convert": map[string]any{"mode": "half_up", "values": []any{
			map[string]any{"amount": "1", "from": "EUR", "to": "USD", "rate": "1.1"},
		}},
	} {
		code, _, body, err := post(s.URL+path, req)
		var p map[string]any
		_ = json.Unmarshal(body, &p)
		if err != nil || code != http.StatusServiceUnavailable || p["code"] != gearkit.CodeDataMissing {
			t.Errorf("%s without its data: %d %s", path, code, body)
		}
	}
	for path, req := range map[string]any{
		"/numbers/round":   map[string]any{"mode": "half_up", "values": []string{"1.5"}},
		"/amounts/chinese": map[string]any{"values": []string{"1.5"}},
		"/dates/chinese":   map[string]any{"values": []string{"2026-01-01"}},
	} {
		if code, _, body, err := post(s.URL+path, req); err != nil || code != http.StatusOK {
			t.Errorf("%s without data packages: %d %s %v", path, code, body, err)
		}
	}
}
