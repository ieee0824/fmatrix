//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && shelfprobe && mirrorprobe && colexprobe))

package method4

import "fmatrix/internal/indexpanel"

var ShelfNames = [...]string{
	"dense", "direct", "lut8", "lookup", "short", "half", "long", "near-table", "mirror-table",
	"full", "tape", "fold11", "fold12", "fold13", "fold13-go",
}

type shelfGo struct{ *indexpanel.ShelfPlan }

func (p shelfGo) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

func PrepareShelf(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(ShelfNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 7 {
		return PrepareColex([...]int{0, 1, 2, 3, 14, 15, 16}[id], a, m, k)
	}
	if id < 9 {
		return PrepareMirror([...]int{11, 13}[id-7], a, m, k)
	}
	mode := [...]indexpanel.ShelfMode{
		indexpanel.ShelfFull, indexpanel.ShelfTape, indexpanel.Shelf11,
		indexpanel.Shelf12, indexpanel.Shelf13, indexpanel.Shelf13,
	}[id-9]
	p, e := indexpanel.PackShelf(a, m, k, mode)
	if e != nil {
		return nil, e
	}
	if id == len(ShelfNames)-1 {
		return shelfGo{p}, nil
	}
	return p, nil
}
