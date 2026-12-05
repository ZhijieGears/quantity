package ops

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ZhijieGears/quantity/gen"
)

func TestProblemsMatchContract(t *testing.T) {
	b, err := os.ReadFile("../contract/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i := strings.Index(s, "\n    ValueProblem:\n")
	m := regexp.MustCompile(`x-extensible-enum: \[([^\]]*)\]`).FindStringSubmatch(s[i:])
	if i < 0 || m == nil {
		t.Fatal("contract has no ValueProblem with x-extensible-enum")
	}
	var want []gen.ValueProblem
	for _, v := range strings.Split(m[1], ",") {
		want = append(want, gen.ValueProblem(strings.TrimSpace(v)))
	}
	if !slices.Equal(Problems, want) {
		t.Errorf("Problems = %v, contract lists %v", Problems, want)
	}
}
