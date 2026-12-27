//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && translateprobe && pricedprobe))

package method4

import "fmatrix/internal/indexpanel"

var PricedNames = [...]string{
	"dense", "direct-or-csr", "lut4", "lut8", "split", "work", "delta", "window", "pair", "blend", "prefix",
	"probe8", "probe64", "price1", "price2",
}

func PreparePriced(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(PricedNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 11 {
		return PrepareTranslate([...]int{0, 1, 2, 3, 4, 5, 10, 11, 12, 13, 15}[id], a, m, k)
	}
	opt := [...][2]int{{2, 8}, {2, 64}, {1, -1}, {2, -1}}[id-11]
	p, _, err := indexpanel.PackPriced(a, m, k, opt[0], opt[1])
	return p, err
}
