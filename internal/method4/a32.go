//go:build arm.6 && armprobe && pathsprobe && frequentprobe && a32probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var A32Names = [...]string{"direct-or-csr", "price", "once", "proof", "clean", "ham-one", "ham-all", "sign-one", "sign-all"}

func PrepareA32(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(A32Names) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return PrepareHot([...]int{0, 4, 6, 8}[id], a, m, k)
	}
	rule := [...]indexpanel.A32Rule{indexpanel.A32Clean, indexpanel.A32Hamming, indexpanel.A32Hamming, indexpanel.A32Signed, indexpanel.A32Signed}[id-4]
	p, _, err := indexpanel.PackA32(a, m, k, [...]int{0, 1, 0, 1, 0}[id-4], rule)
	if err != nil {
		return nil, err
	}
	return p, nil
}
