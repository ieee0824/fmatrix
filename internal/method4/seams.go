//go:build arm.6 && armprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var SeamsNames = [...]string{"signs44", "planes4", "p256", "rawpass", "steppass", "flat", "flat2", "turn2", "join", "join2", "join4"}

func PrepareSeams(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(SeamsNames) {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{1, 3, 4, 6, 8}
	if id < len(controls) {
		return PreparePasses(controls[id], a, m, k)
	}
	return indexpanel.PackSignSeams(a, m, k, id-len(controls))
}
