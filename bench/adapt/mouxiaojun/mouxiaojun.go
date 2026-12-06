// Package mouxiaojun writes Chinese capital amounts (writeChineseAmounts) with MouXiaoJun/cny v1.0.1 from exact cents
// (cny.ConvertCents); it adds no prefix, so the prefix is put in front. It neither reads amounts nor writes or reads
// dates.
package mouxiaojun

import (
	"math/big"

	"github.com/MouXiaoJun/cny"

	"github.com/ZhijieGears/quantity/bench/kit"
)

const defaultPrefix = "人民币"

func Write(in any) any {
	c := kit.Case(in)
	if c["operation"] != "writeChineseAmounts" {
		return kit.Unsupported
	}
	prefix, ok := kit.Params(c)["prefix"].(string)
	if !ok {
		prefix = defaultPrefix
	}
	r, ok := new(big.Rat).SetString(kit.Value(c))
	if !ok {
		return kit.Unsupported
	}
	r.Mul(r, big.NewRat(100, 1))
	if !r.IsInt() || !r.Num().IsInt64() {
		return kit.Unsupported
	}
	s, err := cny.ConvertCents(r.Num().Int64())
	if err != nil {
		return kit.Unsupported
	}
	return prefix + s
}
