//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && translateprobe && pricedprobe && stepsprobe && routeprobe))

package method4

import "fmatrix/internal/indexpanel"

var RoutesNames = [...]string{"dense", "direct-or-csr", "lut4", "lut8", "work", "pair", "probe8", "price2", "fence", "octets", "front4", "carry", "both", "both8"}

func PrepareRoutes(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(RoutesNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 9 {
		return PrepareFence([...]int{0, 1, 2, 3, 4, 5, 8, 9, 12}[id], a, m, k)
	}
	budget := -1
	order := indexpanel.SearchOrder(id - 9)
	if id == 13 {
		order = indexpanel.SearchBoth
		budget = 8
	}
	p, _, err := indexpanel.PackRouted(a, m, k, order, budget)
	return p, err
}
