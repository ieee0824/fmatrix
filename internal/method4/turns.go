//go:build arm.6 && armprobe && alternatingprobe && turnsprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var TurnsNames = [...]string{"dense", "direct-or-csr", "word4", "word-rot", "index", "split", "shared", "signed", "order", "plain", "flip"}

func PrepareTurns(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(TurnsNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 7 {
		return PrepareAlternating([...]int{0, 1, 2, 3, 4, 7, 9}[id], a, m, k)
	}
	p, e := indexpanel.PackTurns(a, m, k, indexpanel.TurnMode(id-7))
	if e != nil {
		return nil, e
	}
	return p, nil
}
