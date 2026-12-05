package quantity

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack/build"

	"github.com/ZhijieGears/quantity/data"
)

var dataDir string

var packages = []string{"units", "spellout"}

func TestMain(m *testing.M) {
	os.Exit(func() int {
		var err error
		if dataDir, err = os.MkdirTemp("", "quantity-data"); err != nil {
			panic(err)
		}
		defer func() { _ = os.RemoveAll(dataDir) }()
		args := []string{"csv", "iso4217", filepath.Join("tests", "data", "iso4217.csv"), dataDir}
		if err := build.Run(Manifest, data.Recipes, args, io.Discard); err != nil {
			panic(err)
		}
		for _, name := range packages {
			args := []string{"build", name, filepath.Join("data", name, "sources"), dataDir}
			if err := build.Run(Manifest, data.Recipes, args, io.Discard); err != nil {
				panic(err)
			}
		}
		return m.Run()
	}())
}

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	return serverWith(t, dataDir)
}

func serverWith(t *testing.T, dir string) *httptest.Server {
	t.Helper()
	h, err := Open(dir)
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

func params(c map[string]any) map[string]any {
	p := map[string]any{}
	if m, ok := c["params"].(map[string]any); ok {
		for k, v := range m {
			p[k] = v
		}
	}
	return p
}

func results(c map[string]any) map[string]any {
	r := map[string]any{}
	for k, v := range c {
		if k != "params" && k != "value" {
			r[k] = v
		}
	}
	return r
}

func post(t *testing.T, url string, body any) (int, string, []byte) {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), out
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

func TestCasesOverHTTP(t *testing.T) {
	s := testServer(t)
	paths := paths(t)
	files, _ := filepath.Glob(filepath.Join("tests", "cases", "*.json"))
	if len(files) != len(paths) {
		t.Fatalf("%d case files for %d operations", len(files), len(paths))
	}
	for _, path := range files {
		raw, _ := os.ReadFile(path)
		var f struct {
			Operation string           `json:"operation"`
			Cases     []map[string]any `json:"cases"`
		}
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatal(err)
		}
		batches := map[string][]map[string]any{}
		var order []string
		for _, c := range f.Cases {
			if list, ok := c["value"].([]any); ok {
				req := params(c)
				req["values"] = list
				code, _, body := post(t, s.URL+paths[f.Operation], req)
				var got map[string]any
				if err := json.Unmarshal(body, &got); code != 200 || err != nil {
					t.Fatalf("%s: status %d %s", f.Operation, code, body)
				}
				if want := results(c); !reflect.DeepEqual(got, want) {
					t.Errorf("%s %v:\n got  %v\n want %v", f.Operation, list, got, want)
				}
				continue
			}
			key, _ := json.Marshal(params(c))
			if _, ok := batches[string(key)]; !ok {
				order = append(order, string(key))
			}
			batches[string(key)] = append(batches[string(key)], c)
		}
		for _, key := range order {
			cases := batches[key]
			req := params(cases[0])
			values := []any{}
			for _, c := range cases {
				values = append(values, c["value"])
			}
			req["values"] = values
			code, _, body := post(t, s.URL+paths[f.Operation], req)
			if code != 200 {
				t.Fatalf("%s: status %d %s", f.Operation, code, body)
			}
			var got struct{ Results []map[string]any }
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatal(err)
			}
			for i, c := range cases {
				if want := results(c); !reflect.DeepEqual(got.Results[i], want) {
					t.Errorf("%s %q:\n got  %v\n want %v", f.Operation, c["value"], got.Results[i], want)
				}
			}
		}
	}
}

func TestRejectedRequests(t *testing.T) {
	s := testServer(t)
	cases := []struct {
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
	for _, c := range cases {
		code, ct, body := post(t, s.URL+c.path, c.body)
		var p map[string]any
		_ = json.Unmarshal(body, &p)
		if code != 400 || ct != "application/problem+json" || p["code"] != gearkit.CodeInvalidRequest || p["retryable"] != false {
			t.Errorf("%s: %d %s %s", c.name, code, ct, body)
		}
	}
	code, _, body := post(t, s.URL+"/nope", map[string]any{"values": []string{"x"}})
	if code != 404 || !strings.Contains(string(body), gearkit.CodeNotFound) {
		t.Errorf("unknown path: %d %s", code, body)
	}
}

func TestOperationsWithoutTheirData(t *testing.T) {
	s := serverWith(t, t.TempDir())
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
		code, _, body := post(t, s.URL+path, req)
		var p map[string]any
		_ = json.Unmarshal(body, &p)
		if code != http.StatusServiceUnavailable || p["code"] != gearkit.CodeDataMissing {
			t.Errorf("%s without its data: %d %s", path, code, body)
		}
	}
	for path, req := range map[string]any{
		"/numbers/round":   map[string]any{"mode": "half_up", "values": []string{"1.5"}},
		"/amounts/chinese": map[string]any{"values": []string{"1.5"}},
		"/dates/chinese":   map[string]any{"values": []string{"2026-01-01"}},
	} {
		if code, _, body := post(t, s.URL+path, req); code != http.StatusOK {
			t.Errorf("%s without data packages: %d %s", path, code, body)
		}
	}
}

func TestManifestListsTheBuiltPackages(t *testing.T) {
	for _, name := range packages {
		if err := build.Run(Manifest, data.Recipes, []string{"release", name, filepath.Join(dataDir, name+".gpk")}, io.Discard); err != nil {
			t.Error(err)
		}
	}
}
