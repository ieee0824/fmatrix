//go:build arm.6 && armprobe && digitprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var TriosNames = [...]string{
	"dense", "direct-or-csr", "fast4", "fast8", "solo", "pair", "pair-ops", "third", "ops", "space", "safe",
}

func PrepareTrios(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(TriosNames) || k != 64 && k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 2 {
		return PrepareDigit(2*id, a, m, k)
	}
	p, err := indexpanel.PackTrios(a, m, k, indexpanel.TrioMode(id-2))
	if err != nil {
		return nil, err
	}
	return p, nil
}
