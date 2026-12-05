package ops

import (
	"math/big"
	"sort"

	"github.com/ZhijieGears/quantity/gen"
)

type AllocateOptions struct {
	Method gen.AllocateRequestMethod
	Places int
	Mode   gen.RoundingMode
}

func allocateProblem(p gen.ValueProblem) gen.AllocateResult {
	return gen.AllocateResult{Problem: gen.NewOptValueProblem(p)}
}

func Allocate(o AllocateOptions, a gen.Allocation) gen.AllocateResult {
	total, p := ParseDecimal(string(a.Total))
	if p != "" {
		return allocateProblem(p)
	}
	weights := make([]Decimal, len(a.Weights))
	for i, w := range a.Weights {
		if weights[i], p = ParseDecimal(string(w)); p != "" {
			return allocateProblem(p)
		}
		if weights[i].Sign() < 0 {
			return allocateProblem(ProblemNegativeWeight)
		}
	}
	units := total.RoundExp(-o.Places, gen.RoundingModeDown)
	if total.exp < -o.Places {
		x, y, _ := align(&total, &units)
		if x.Cmp(y) != 0 {
			return allocateProblem(ProblemTotalNotOnPlaces)
		}
	}
	minExp := 0
	for i := range weights {
		minExp = min(minExp, weights[i].exp)
	}
	w := make([]*big.Int, len(weights))
	sum := new(big.Int)
	for i := range weights {
		w[i] = new(big.Int).Mul(&weights[i].coef, pow10(weights[i].exp-minExp))
		sum.Add(sum, w[i])
	}
	if sum.Sign() == 0 {
		return allocateProblem(ProblemZeroWeights)
	}
	neg := units.coef.Sign() < 0
	u := new(big.Int).Abs(&units.coef)
	var shares []*big.Int
	switch o.Method {
	case gen.AllocateRequestMethodLargestRemainder, gen.AllocateRequestMethodInOrder:
		shares = cutDown(o.Method, u, w, sum)
	case gen.AllocateRequestMethodToLast, gen.AllocateRequestMethodToLargest:
		shares = roundAndAbsorb(o, u, w, sum)
	}
	out := make([]string, len(shares))
	for i, s := range shares {
		var d Decimal
		d.coef.Set(s)
		if neg {
			d.coef.Neg(&d.coef)
		}
		d.exp = units.exp
		out[i] = d.String()
	}
	return gen.AllocateResult{Shares: out}
}

func cutDown(method gen.AllocateRequestMethod, u *big.Int, w []*big.Int, sum *big.Int) []*big.Int {
	shares := make([]*big.Int, len(w))
	rems := make([]*big.Int, len(w))
	left := new(big.Int).Set(u)
	for i := range w {
		shares[i], rems[i] = new(big.Int).QuoRem(new(big.Int).Mul(u, w[i]), sum, new(big.Int))
		left.Sub(left, shares[i])
	}
	order := make([]int, 0, len(w))
	for i := range w {
		if w[i].Sign() > 0 {
			order = append(order, i)
		}
	}
	if method == gen.AllocateRequestMethodLargestRemainder {
		sort.SliceStable(order, func(a, b int) bool { return rems[order[a]].Cmp(rems[order[b]]) > 0 })
	}
	for k := 0; left.Sign() > 0; k++ {
		shares[order[k]].Add(shares[order[k]], bigOne)
		left.Sub(left, bigOne)
	}
	return shares
}

func roundAndAbsorb(o AllocateOptions, u *big.Int, w []*big.Int, sum *big.Int) []*big.Int {
	absorb := -1
	for i := range w {
		switch {
		case w[i].Sign() == 0:
		case o.Method == gen.AllocateRequestMethodToLast:
			absorb = i
		case absorb < 0 || w[i].Cmp(w[absorb]) > 0:
			absorb = i
		}
	}
	shares := make([]*big.Int, len(w))
	left := new(big.Int).Set(u)
	for i := range w {
		if i == absorb {
			continue
		}
		shares[i] = divRound(new(big.Int).Mul(u, w[i]), sum, o.Mode)
		left.Sub(left, shares[i])
	}
	shares[absorb] = left
	return shares
}
