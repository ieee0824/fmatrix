//go:build arm.6 && armprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && !purego

package method4

import (
	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var QuadsNames = [...]string{"dense", "index", "word4", "word-rot", "center", "early", "pair", "plain", "hide", "jump", "prime", "choose", "tile-jump"}

func PrepareQuads(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(QuadsNames) || k != 128 || len(recipes) != arbor.Size*arbor.Choices {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareBias([...]int{0, 1, 2, 3, 5, 7}[id], a, m, k, recipes)
	}
	if id == 11 {
		return indexpanel.PackTiles(a, m, k, indexpanel.TileChoose)
	}
	if id == 12 {
		return indexpanel.PackQuads(a, m, k, indexpanel.QuadsTileJump, nil)
	}
	r := (*arbor.Recipe)(recipes[arbor.Center*arbor.Size:])
	return indexpanel.PackQuads(a, m, k, indexpanel.QuadsMode(id-6), r)
}
