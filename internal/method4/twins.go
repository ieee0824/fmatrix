//go:build arm.6 && armprobe && paintprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var TwinsNames = [...]string{
	"dense", "direct-or-csr", "lut4", "lut8", "tight", "pair", "fast4", "fast8", "fast-tight", "fast-pair",
	"greedy", "bound", "match", "rent",
}

func PrepareTwins(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(TwinsNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareStrips([...]int{0, 1, 2, 3, 7, 9}[id], a, m, k)
	}
	p, err := indexpanel.PackTwins(a, m, k, indexpanel.TwinMode(id-6))
	if err != nil {
		return nil, err
	}
	return p, nil
}
