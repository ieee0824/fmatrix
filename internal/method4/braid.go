//go:build arm.6 && armprobe && openingprobe && braidprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var BraidNames = [...]string{"dense", "borrow", "word4", "stream4", "stream8", "sparse", "fold32", "issue32", "carry32", "flat4", "pipe4", "pipe65", "pipe64", "pipe67", "pipe74"}

func PrepareBraid(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(BraidNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareOpening([...]int{0, 1, 3, 7, 9, 10}[id], a, m, k)
	}
	p, e := indexpanel.BindBraid(a, m, k, indexpanel.BraidMode(id-6))
	if e != nil {
		return nil, e
	}
	return p, nil
}
