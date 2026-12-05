package ops

import (
	"math/big"
	"math/rand/v2"
	"testing"

	"github.com/ZhijieGears/quantity/gen"
)

func TestSmallAllocationMatchesBig(t *testing.T) {
	methods := []gen.AllocateRequestMethod{
		gen.AllocateRequestMethodLargestRemainder, gen.AllocateRequestMethodInOrder,
		gen.AllocateRequestMethodToLast, gen.AllocateRequestMethodToLargest,
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		limit := []int64{3, 100, 1 << 20, 1 << 60}[rng.IntN(4)]
		u := uint64(rng.Int64N(limit))
		w := make([]uint64, 1+rng.IntN(6))
		var sum uint64
		for i := range w {
			if rng.IntN(4) > 0 {
				w[i] = uint64(rng.Int64N(limit))
			}
			sum += w[i]
		}
		if sum == 0 {
			continue
		}
		bw := make([]*big.Int, len(w))
		for i := range w {
			bw[i] = new(big.Int).SetUint64(w[i])
		}
		bu, bsum := new(big.Int).SetUint64(u), new(big.Int).SetUint64(sum)
		for _, m := range methods {
			for _, mode := range gen.RoundingModeHalfEven.AllValues() {
				o := AllocateOptions{Method: m, Mode: mode}
				var got []uint64
				var want []*big.Int
				negative := -1
				if m == gen.AllocateRequestMethodLargestRemainder || m == gen.AllocateRequestMethodInOrder {
					got, want = cutDown64(m, u, w, sum), cutDown(m, bu, bw, bsum)
				} else {
					got, negative = roundAndAbsorb64(o, u, w, sum)
					want = roundAndAbsorb(o, bu, bw, bsum)
				}
				for i := range got {
					g := new(big.Int).SetUint64(got[i])
					if i == negative {
						g.Neg(g)
					}
					if want[i].Cmp(g) != 0 {
						t.Fatalf("%s %s u=%d w=%v: share %d is %s, want %s", m, mode, u, w, i, g, want[i])
					}
				}
			}
		}
	}
}
