//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && insideprobe))

package method4

import "fmatrix/internal/indexpanel"

var InsideNames = [...]string{
	"dense", "direct-or-csr", "lut8", "ragged", "tail",
	"inside-r", "inside-t", "wide-r", "stream-r", "quick-r", "quick-t",
	"left-r", "left-t", "left-any",
}

func PrepareInside(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(InsideNames) {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1, 2, 3, 4:
		return PrepareTail([...]int{0, 1, 3, 7, 9}[id], a, m, k)
	case 5, 7, 8, 9:
		p, e := indexpanel.PackRagged(a, m, k, indexpanel.AxisMin)
		if e != nil {
			return nil, e
		}
		return p.InsideKernel(id == 7 || id == 9, id == 8 || id == 9), nil
	case 6, 10:
		p, e := indexpanel.PackTail(a, m, k, indexpanel.RadixMin)
		if e != nil {
			return nil, e
		}
		return p.Inside(id == 10), nil
	default:
		return indexpanel.PackInside(a, m, k, indexpanel.InsideFormat(id-10))
	}
}
