//go:build arm.6 && armprobe && turnsprobe && arborprobe && !purego

package method4

import (
	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var ArborNames = [...]string{"dense", "direct-or-csr", "word4", "word-rot", "index", "shared", "signed", "tree", "positive", "center", "hybrid", "narrow", "lengths"}

// The host supplies a fixed, validated set of pair definitions per
// matrix. Both guests rebuild every per-row selector from raw A.
func PrepareArbor(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(ArborNames) || k != 128 || len(recipes) != arbor.Size*arbor.Choices {
		return nil, indexpanel.ErrShape
	}
	if id < 7 {
		return PrepareTurns([...]int{0, 1, 2, 3, 4, 6, 7}[id], a, m, k)
	}
	v := min(id-7, arbor.Hybrid) * arbor.Size
	r := (*arbor.Recipe)(recipes[v : v+arbor.Size])
	p, e := indexpanel.PackArbor(a, m, k, indexpanel.ArborMode(id-7), r)
	if e != nil {
		return nil, e
	}
	return p, nil
}
