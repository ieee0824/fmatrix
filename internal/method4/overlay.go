//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && overlayprobe && shelfprobe && mirrorprobe && colexprobe))

package method4

import "fmatrix/internal/indexpanel"

var OverlayNames = [...]string{
	"dense", "direct", "lut8", "lookup", "half", "long", "near-table", "mirror-table",
	"fold11", "fold12", "fold13",
	"over8", "over9", "over10", "over11", "over12", "over13", "over14", "over13-go",
}

type overlayGo struct{ *indexpanel.OverlayPlan }

func (p overlayGo) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

func PrepareOverlay(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(OverlayNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 11 {
		return PrepareShelf([...]int{0, 1, 2, 3, 5, 6, 7, 8, 11, 12, 13}[id], a, m, k)
	}
	width := id - 11 + 8
	portable := id == len(OverlayNames)-1
	if portable {
		width = 13
	}
	p, e := indexpanel.PackOverlay(a, m, k, width)
	if e != nil {
		return nil, e
	}
	if portable {
		return overlayGo{p}, nil
	}
	return p, nil
}
