//go:build arm.6 && armprobe && turnsprobe && overlapprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var OverlapNames = [...]string{"dense", "direct-or-csr", "word4", "word-rot", "index", "shared", "signed", "order", "flip", "aligned", "tuned", "book", "window", "stagger", "endpoint"}

func PrepareOverlap(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(OverlapNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 9 {
		return PrepareTurns([...]int{0, 1, 2, 3, 4, 6, 7, 8, 10}[id], a, m, k)
	}
	p, e := indexpanel.PackSignedWindow(a, m, k, indexpanel.WindowMode(id-9))
	if e != nil {
		return nil, e
	}
	return p, nil
}
