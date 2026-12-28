//go:build arm.6 && armprobe && turnsprobe && arborprobe && biasprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var BiasNames = [...]string{"dense", "index", "word4", "word-rot", "positive", "center", "control", "early"}

func PrepareBias(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(BiasNames) {
		return nil, indexpanel.ErrShape
	}
	source := [...]int{0, 4, 2, 3, 8, 9, 9, 9}
	p, err := PrepareArbor(source[id], a, m, k, recipes)
	if err != nil || id < 6 {
		return p, err
	}
	left, ok := p.(*indexpanel.Arbor)
	if !ok {
		return nil, indexpanel.ErrShape
	}
	return indexpanel.NewBias(left, id == 7)
}
