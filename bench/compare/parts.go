package compare

import (
	"fmt"
	"slices"
)

type Candidate struct {
	Name      string
	Footprint string
}

const Own = "自己写"

type Part struct {
	Name       string
	File       string
	Candidates []Candidate
}

var Parts []Part

func Find(names []string) ([]Part, error) {
	if len(names) == 0 {
		return Parts, nil
	}
	var out []Part
	for _, n := range names {
		i := slices.IndexFunc(Parts, func(p Part) bool { return p.Name == n })
		if i < 0 {
			return nil, fmt.Errorf("no part named %q", n)
		}
		out = append(out, Parts[i])
	}
	return out, nil
}
