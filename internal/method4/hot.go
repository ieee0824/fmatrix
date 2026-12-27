//go:build arm.6 && armprobe && pathsprobe && frequentprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var HotNames = [...]string{"direct-or-csr", "fast4", "rot8", "live", "price", "both4", "once", "four", "proof"}

func PrepareHot(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(HotNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareVotes([...]int{0, 1, 2, 5, 6, 11}[id], a, m, k)
	}
	p, _, err := indexpanel.PackHot(a, m, k, [...]int{1, 4, 0}[id-6])
	if err != nil {
		return nil, err
	}
	return p, nil
}
