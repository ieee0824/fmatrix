//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && translateprobe && pricedprobe && stepsprobe))

package method4

import "fmatrix/internal/indexpanel"

var FenceNames = [...]string{"dense", "direct-or-csr", "lut4", "lut8", "work", "pair", "blend", "prefix", "probe8", "price2", "steps", "fence8", "fence"}

func PrepareFence(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(FenceNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 10 {
		return PreparePriced([...]int{0, 1, 2, 3, 5, 8, 9, 10, 11, 14}[id], a, m, k)
	}
	if id == 10 {
		p, _, e := indexpanel.PackSteps(a, m, k, -1)
		return p, e
	}
	budget := -1
	if id == 11 {
		budget = 8
	}
	p, _, e := indexpanel.PackFence(a, m, k, budget)
	return p, e
}
