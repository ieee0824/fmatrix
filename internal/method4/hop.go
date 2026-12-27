//go:build arm.6 && armprobe && digitprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var HopNames = [...]string{
	"fast4", "fast8",
	"step4", "step6", "step7", "step8",
	"lead4", "lead6", "lead7", "lead8",
	"hop4", "hop6", "hop7",
	"pair4", "pair6", "pair7",
	"addr4", "addr6", "addr7", "addr8",
}

func PrepareHop(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(HopNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 2 {
		return PrepareTrios(2+id, a, m, k)
	}
	name := HopNames[id]
	mode := indexpanel.HopStep
	switch name[0] {
	case 'l':
		mode = indexpanel.HopLead
	case 'h':
		mode = indexpanel.HopDelta
	case 'p':
		mode = indexpanel.HopPair
	case 'a':
		mode = indexpanel.HopAddress
	}
	p, err := indexpanel.PackHop(a, m, int(name[len(name)-1]-'0'), mode)
	if err != nil {
		return nil, err
	}
	return p, nil
}
