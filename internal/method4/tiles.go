//go:build arm.6 && armprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var TilesNames = [...]string{"dense", "index", "word4", "word-rot", "early", "fixed", "sample", "choose", "exact", "scalar", "paired", "ahead", "offsets"}

func PrepareTiles(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(TilesNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 5 {
		return PrepareBias([...]int{0, 1, 2, 3, 7}[id], a, m, k, recipes)
	}
	return indexpanel.PackTiles(a, m, k, indexpanel.TileMode(id-5))
}
