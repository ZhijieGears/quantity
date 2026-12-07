package main

import (
	"math/big"
	"sort"
)

// opAllocate is allocateAmounts of contract/openapi.yaml (quantity 0.2.0) (AllocateRequest.method): the total is split
// in proportion to the weights into shares that are whole units of 10^-places and add up to the total exactly; a
// negative total is split as its absolute value and every share negated. The problems are checked in the order the
// value is read: the total, the weights one by one, then the weights' signs and sum, then the total's places.
func opAllocate(params obj, value any) obj {
	v := asObject(value)
	total, p := parseDecimal(asText(v["total"]))
	if p != "" {
		return problem(p)
	}
	var weights []*big.Rat
	for _, w := range asList(v["weights"]) {
		d, p := parseDecimal(asText(w))
		if p != "" {
			return problem(p)
		}
		weights = append(weights, d.value)
	}
	sum := new(big.Rat)
	for _, w := range weights {
		if w.Sign() < 0 {
			return problem("negative_weight")
		}
		sum.Add(sum, w)
	}
	if sum.Sign() == 0 {
		return problem("zero_weights")
	}
	places, _ := integer(params, "places")
	unit := pow10(-places)
	units := new(big.Rat).Quo(new(big.Rat).Abs(total.value), unit)
	if !units.IsInt() {
		return problem("total_not_on_places")
	}
	n := units.Num()
	exact := make([]*big.Rat, len(weights))
	for i, w := range weights {
		exact[i] = new(big.Rat).Quo(new(big.Rat).Mul(new(big.Rat).SetInt(n), w), sum)
	}
	var shares []*big.Int
	switch str(params, "method") {
	case "largest_remainder":
		shares = largestRemainder(exact, n)
	case "in_order":
		shares = inOrder(exact, weights, n)
	case "to_last", "to_largest":
		mode := str(params, "mode")
		if mode == "" {
			mode = "half_up"
		}
		shares = toOne(exact, weights, n, mode, str(params, "method") == "to_largest")
	default:
		panic("unknown method " + str(params, "method"))
	}
	out := make([]any, len(shares))
	for i, s := range shares {
		r := new(big.Rat).Mul(new(big.Rat).SetInt(s), unit)
		if total.value.Sign() < 0 {
			r.Neg(r)
		}
		out[i] = format(r, places)
	}
	return obj{"shares": out}
}

func floors(exact []*big.Rat, n *big.Int) ([]*big.Int, int64) {
	shares := make([]*big.Int, len(exact))
	left := new(big.Int).Set(n)
	for i, e := range exact {
		shares[i] = new(big.Int).Div(e.Num(), e.Denom())
		left.Sub(left, shares[i])
	}
	return shares, left.Int64()
}

// largestRemainder (AllocateRequest.method of contract quantity 0.2.0): every share cut down to whole units, then the
// units left over one each to the shares with the largest remainders, the earlier share first on equal remainders
// (Hare/Niemeyer, largest remainder method; the Bundeswahlleiterin's glossary entry,
// https://bundeswahlleiterin.de/service/glossar/h/hare-niemeyer.html).
func largestRemainder(exact []*big.Rat, n *big.Int) []*big.Int {
	shares, left := floors(exact, n)
	order := make([]int, len(exact))
	rem := make([]*big.Rat, len(exact))
	for i, e := range exact {
		order[i] = i
		rem[i] = new(big.Rat).Sub(e, new(big.Rat).SetInt(shares[i]))
	}
	sort.SliceStable(order, func(a, b int) bool { return rem[order[a]].Cmp(rem[order[b]]) > 0 })
	for k := int64(0); k < left; k++ {
		shares[order[k]].Add(shares[order[k]], big.NewInt(1))
	}
	return shares
}

// inOrder (AllocateRequest.method of contract quantity 0.2.0): every share cut down to whole units, then the units left
// over one each to the shares in order, skipping shares of weight zero (Fowler, Patterns of Enterprise Application
// Architecture, Money.allocate).
func inOrder(exact, weights []*big.Rat, n *big.Int) []*big.Int {
	shares, left := floors(exact, n)
	for i := 0; left > 0; i = (i + 1) % len(shares) {
		if weights[i].Sign() != 0 {
			shares[i].Add(shares[i], big.NewInt(1))
			left--
		}
	}
	return shares
}

// toOne (AllocateRequest.method of contract quantity 0.2.0): every share rounded by the mode, and one share of non-zero
// weight takes the difference to the total: the last one (to_last, 尾差挤到最后一项) or the one of the largest weight, the
// first of equal weights (to_largest).
func toOne(exact, weights []*big.Rat, n *big.Int, mode string, largest bool) []*big.Int {
	taker := -1
	for i, w := range weights {
		if w.Sign() == 0 {
			continue
		}
		if !largest || taker < 0 || w.Cmp(weights[taker]) > 0 {
			taker = i
		}
	}
	shares := make([]*big.Int, len(exact))
	rest := new(big.Int).Set(n)
	for i, e := range exact {
		if i == taker {
			continue
		}
		shares[i] = roundToInteger(e, mode)
		rest.Sub(rest, shares[i])
	}
	shares[taker] = rest
	return shares
}
