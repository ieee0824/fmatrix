//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && duoprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var DuoNames = [...]string{
	"base2", "serial2", "issue2", "pad2", "word2", "early2",
	"base4", "serial4", "issue4", "pad4", "word4", "early4",
}

func PrepareDuo(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(DuoNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	var p *indexpanel.BitCutPlan
	var err error
	if id < 6 {
		p, err = indexpanel.PackPeel(a, m, k, 16, true)
	} else {
		p, err = indexpanel.PackGrid(a, m, true)
	}
	if err != nil || p.Groups() != 2+2*(id/6) {
		return nil, indexpanel.ErrShape
	}
	q, err := indexpanel.PackDuo(p, indexpanel.DuoMode(id%6))
	if err != nil {
		return nil, err
	}
	return q, nil
}
