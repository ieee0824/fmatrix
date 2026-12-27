//go:build arm.6 && armprobe && paintprobe && digitprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && basesprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var BasesNames = [...]string{
	"direct-or-csr", "fast-pair", "join", "apart", "offset", "lane256", "lanefit",
}

func PrepareBases(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(BasesNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 3 {
		for j, name := range HingeNames {
			if name == BasesNames[id] {
				return PrepareHinge(j, a, m, k)
			}
		}
		return nil, indexpanel.ErrShape
	}
	p, err := indexpanel.PackBases(a, m, k, indexpanel.BasesMode(id-3))
	if err != nil {
		return nil, err
	}
	return p, nil
}
