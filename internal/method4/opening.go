//go:build arm.6 && armprobe && alternatingprobe && openingprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var OpeningNames = [...]string{"dense", "borrow", "direct-or-csr", "word4", "word8", "word-rot", "index", "stream4", "keep4", "stream8", "sparse"}

func PrepareOpening(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(OpeningNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id == 4 {
		return PrepareOctets(7, a, m, k)
	}
	if id < 7 {
		return PrepareAlternating([...]int{0, 0, 1, 2, 0, 3, 4}[id], a, m, k)
	}
	p, e := indexpanel.BindOpening(a, m, k, indexpanel.OpeningMode(id-7))
	if e != nil {
		return nil, e
	}
	return p, nil
}
