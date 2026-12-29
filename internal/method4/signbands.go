//go:build arm.6 && armprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var SignbandsNames = [...]string{"signs42", "signs44", "signs672", "signs674", "rows2", "planes2", "rows4", "planes4", "r256s", "p256s", "r128", "p128", "r256", "p256", "r384", "p384", "r512", "p512", "r768", "p768"}

func PrepareSignbands(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(SignbandsNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return indexpanel.PackTritSigns(a, m, k, id)
	}
	// (mode, height, planes) in dispatch order.
	formats := [...]struct {
		mode, rows int
		planes     bool
	}{
		{2, 4096, false},
		{2, 4096, true},
		{3, 4096, false},
		{3, 4096, true},
		{2, 256, false},
		{2, 256, true},
		{3, 128, false},
		{3, 128, true},
		{3, 256, false},
		{3, 256, true},
		{3, 384, false},
		{3, 384, true},
		{3, 512, false},
		{3, 512, true},
		{3, 768, false},
		{3, 768, true},
	}
	f := formats[id-4]
	return indexpanel.PackTritSignBands(a, m, k, f.mode, f.rows, f.planes)
}
