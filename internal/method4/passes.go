//go:build arm.6 && armprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var PassesNames = [...]string{"signs42", "signs44", "rows4", "planes4", "p256", "rawrow", "rawpass", "steprow", "steppass"}

func PreparePasses(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(PassesNames) {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{0, 1, 6, 7, 13}
	if id < len(controls) {
		return PrepareSignbands(controls[id], a, m, k)
	}
	return indexpanel.PackSignPasses(a, m, k, id-len(controls))
}
