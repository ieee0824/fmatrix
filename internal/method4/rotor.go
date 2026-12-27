//go:build arm.6 && armprobe && digitprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var RotorNames = [...]string{
	"fast8", "pair6", "pair7", "addr6", "addr7", "addr8",
	"pos6", "pos7", "pos8", "rot6", "rot7", "rot8",
	"bulk6", "bulk7", "bulk8", "ten6", "ten7", "ten8", "tight6", "tight7",
}

func PrepareRotor(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(RotorNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		for j, name := range HopNames {
			if name == RotorNames[id] {
				return PrepareHop(j, a, m, k)
			}
		}
		return nil, indexpanel.ErrShape
	}
	field := RotorNames[id]
	p, err := indexpanel.PackRotor(a, m, int(field[len(field)-1]-'0'), indexpanel.RotorMode((id-6)/3))
	if err != nil {
		return nil, err
	}
	return p, nil
}
