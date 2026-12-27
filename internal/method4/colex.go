//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && colexprobe))

package method4

import "fmatrix/internal/indexpanel"

var ColexNames = [...]string{
	"dense", "direct", "lut8", "lookup",
	"path", "broom", "wide", "jump",
	"path-table", "broom-table", "wide-table", "jump-table",
	"star", "tree", "short", "half", "long", "broom-go", "half-go",
}

type colexGo struct{ *indexpanel.ColexPlan }

func (p colexGo) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

func PrepareColex(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(ColexNames) {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0:
		return Prepare("dense", a, m, k)
	case 1:
		return indexpanel.PackDirect(a, m, k)
	case 2:
		return indexpanel.PackBinaryLUT(a, m, k, 8)
	case 3:
		return indexpanel.PackBinaryHalves(a, m, k)
	}
	mode := [...]indexpanel.ColexMode{
		indexpanel.ColexPath, indexpanel.ColexBroom, indexpanel.ColexWide, indexpanel.ColexJump,
		indexpanel.ColexPathTable, indexpanel.ColexBroomTable, indexpanel.ColexWideTable, indexpanel.ColexJumpTable,
		indexpanel.ColexStar, indexpanel.ColexTree, indexpanel.ColexShort, indexpanel.ColexHalf, indexpanel.ColexLong,
		indexpanel.ColexBroom, indexpanel.ColexHalf,
	}[id-4]
	p, e := indexpanel.PackColex(a, m, k, mode)
	if e != nil {
		return nil, e
	}
	if id >= len(ColexNames)-2 {
		return colexGo{p}, nil
	}
	return p, nil
}
