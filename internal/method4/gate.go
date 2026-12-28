//go:build arm.6 && armprobe && gateprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && !purego

package method4

import (
	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var GateNames = [...]string{"dense", "index", "word4", "word-rot", "early", "pair", "jump", "prime", "mean", "tail", "shadow", "flags", "pull"}

func PrepareGate(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(GateNames) || k != 128 || len(recipes) != arbor.Size*arbor.Choices {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{0, 1, 2, 3, 5, 6, 9, 10}
	if id < len(controls) {
		return PrepareQuads(controls[id], a, m, k, recipes)
	}
	r := (*arbor.Recipe)(recipes[arbor.Center*arbor.Size:])
	if id == 8 || id == 9 {
		p, err := indexpanel.PackArbor(a, m, k, indexpanel.ArborCenter, r)
		if err != nil {
			return nil, err
		}
		q, wide, err := p.GatePrime(id == 9)
		if err != nil {
			return nil, err
		}
		if wide {
			return q, nil
		}
		return indexpanel.NewBias(p, true)
	}
	q, err := indexpanel.PackQuads(a, m, k, indexpanel.QuadsPrime, r)
	if err != nil {
		return nil, err
	}
	return indexpanel.NewGateTail(q, id-10)
}
