package ops

import (
	"math/big"
	"math/bits"
	"sort"
	"strconv"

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
	neg := units.coef.Sign() < 0
	u := new(big.Int).Abs(&units.coef)
	if u64, w64, sum64, ok := small(u, weights, minExp); ok {
		if sum64 == 0 {
			return allocateProblem(ProblemZeroWeights)
		}
		var shares []uint64
		negative := -1
		switch o.Method {
		case gen.AllocateRequestMethodLargestRemainder, gen.AllocateRequestMethodInOrder:
			shares = cutDown64(o.Method, u64, w64, sum64)
		case gen.AllocateRequestMethodToLast, gen.AllocateRequestMethodToLargest:
			shares, negative = roundAndAbsorb64(o, u64, w64, sum64)
		}
		out := make([]string, len(shares))
		var buf [20]byte
		for i, s := range shares {
			out[i] = number{neg: neg != (i == negative), digits: strconv.AppendUint(buf[:0], s, 10), exp: units.exp}.String()
		}
		return gen.AllocateResult{Shares: out}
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
		shares[order[k]].Add(shares[order[k]], bigs.get().one)
		left.Sub(left, bigs.get().one)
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

func small(u *big.Int, weights []Decimal, minExp int) (uint64, []uint64, uint64, bool) {
	if u.BitLen() > 63 {
		return 0, nil, 0, false
	}
	w := make([]uint64, len(weights))
	var sum uint64
	for i := range weights {
		if !weights[i].coef.IsUint64() {
			return 0, nil, 0, false
		}
		v := weights[i].coef.Uint64()
		for range weights[i].exp - minExp {
			hi, lo := bits.Mul64(v, 10)
			if hi != 0 {
				return 0, nil, 0, false
			}
			v = lo
		}
		var carry uint64
		if sum, carry = bits.Add64(sum, v, 0); carry != 0 {
			return 0, nil, 0, false
		}
		w[i] = v
	}
	return u.Uint64(), w, sum, true
}

func mulDiv(u, w, sum uint64) (uint64, uint64) {
	hi, lo := bits.Mul64(u, w)
	return bits.Div64(hi, lo, sum)
}

func cutDown64(method gen.AllocateRequestMethod, u uint64, w []uint64, sum uint64) []uint64 {
	shares := make([]uint64, len(w))
	rems := make([]uint64, len(w))
	left := u
	for i := range w {
		shares[i], rems[i] = mulDiv(u, w[i], sum)
		left -= shares[i]
	}
	order := make([]int, 0, len(w))
	for i := range w {
		if w[i] > 0 {
			order = append(order, i)
		}
	}
	if method == gen.AllocateRequestMethodLargestRemainder {
		sort.SliceStable(order, func(a, b int) bool { return rems[order[a]] > rems[order[b]] })
	}
	for k := 0; left > 0; k++ {
		shares[order[k]]++
		left--
	}
	return shares
}

func roundAndAbsorb64(o AllocateOptions, u uint64, w []uint64, sum uint64) ([]uint64, int) {
	absorb := -1
	for i := range w {
		switch {
		case w[i] == 0:
		case o.Method == gen.AllocateRequestMethodToLast:
			absorb = i
		case absorb < 0 || w[i] > w[absorb]:
			absorb = i
		}
	}
	shares := make([]uint64, len(w))
	var rounded uint64
	for i := range w {
		if i == absorb {
			continue
		}
		q, r := mulDiv(u, w[i], sum)
		if r != 0 && roundAway(o.Mode, false, false, q&1 == 1, cmpUint(r, sum-r)) {
			q++
		}
		shares[i] = q
		rounded += q
	}
	if rounded > u {
		shares[absorb] = rounded - u
		return shares, absorb
	}
	shares[absorb] = u - rounded
	return shares, -1
}

func cmpUint(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
