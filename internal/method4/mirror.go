//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && mirrorprobe && colexprobe))

package method4

import "fmatrix/internal/indexpanel"

var MirrorNames = [...]string{
	"dense", "direct", "lut8", "lookup", "path", "path-table", "jump-table", "half",
	"near", "last", "mirror", "near-table", "last-table", "mirror-table",
	"level1", "level2", "level3", "mirror-go", "level3-go",
}

type mirrorGo struct{ *indexpanel.MirrorPlan }

func (p mirrorGo) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

func PrepareMirror(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(MirrorNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 8 {
		return PrepareColex([...]int{0, 1, 2, 3, 4, 8, 11, 15}[id], a, m, k)
	}
	mode := [...]indexpanel.MirrorMode{
		indexpanel.MirrorPath, indexpanel.MirrorLast, indexpanel.MirrorAll,
		indexpanel.MirrorPathTable, indexpanel.MirrorLastTable, indexpanel.MirrorAllTable,
		indexpanel.MirrorLevel1, indexpanel.MirrorLevel2, indexpanel.MirrorLevel3,
		indexpanel.MirrorAll, indexpanel.MirrorLevel3,
	}[id-8]
	p, e := indexpanel.PackMirror(a, m, k, mode)
	if e != nil {
		return nil, e
	}
	if id >= len(MirrorNames)-2 {
		return mirrorGo{p}, nil
	}
	return p, nil
}
