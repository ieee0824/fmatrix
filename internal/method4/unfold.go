//go:build arm.6 && armprobe && unfoldprobe && threadprobe && reedprobe && claspprobe && ribbonprobe && sproutprobe && quadsprobe && !purego

package method4

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var UnfoldNames = [...]string{"dense", "index", "word4", "word-rot", "sized", "choose", "cross", "greedy", "expand", "reed", "bridge", "free", "one", "bank", "price", "round8", "round", "pad3", "pad7", "pad"}

func PrepareUnfold(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(UnfoldNames) || k != 128 || len(recipes) != arbor.Size*arbor.Choices {
		return nil, indexpanel.ErrShape
	}
	if id < 8 {
		return PrepareThread(id, a, m, k, recipes)
	}
	r := (*arbor.Recipe)(recipes[arbor.Center*arbor.Size:])
	hint := int(binary.LittleEndian.Uint32(recipes))
	switch id {
	case 8:
		return indexpanel.PackRibbon(a, m, k, indexpanel.RibbonExpand, r, hint)
	case 9:
		return indexpanel.PackReed(a, m, k, r, hint)
	case 10:
		return indexpanel.PackThreadFast(a, m, k, r, hint)
	case 11:
		return indexpanel.PackUnfold(a, m, k, r, hint)
	case 12:
		return indexpanel.PackUnfoldOne(a, m, k, r, hint)
	case 13:
		return indexpanel.PackUnfoldBank(a, m, k, r, hint)
	case 14:
		return indexpanel.PackUnfoldPriced(a, m, k, r, hint, 0)
	case 15:
		return indexpanel.PackUnfoldPriced(a, m, k, r, hint, 7)
	case 16:
		return indexpanel.PackUnfoldPriced(a, m, k, r, hint, 123)
	case 17:
		return indexpanel.PackUnfoldPad(a, m, k, r, hint, 3)
	case 18:
		return indexpanel.PackUnfoldPad(a, m, k, r, hint, 7)
	default:
		return indexpanel.PackUnfoldPad(a, m, k, r, hint, 123)
	}
}
