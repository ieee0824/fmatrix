//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && cutsprobe))

package method4

import "fmatrix/internal/indexpanel"

var ColumnCutNames = [...]string{
	"dense", "ones-or-csr", "direct", "panel-byte", "lut4", "lut8",
	"path2", "path3", "plain3", "mean2", "mean3", "bound3", "go3", "rescue3", "union3", "blocks3",
}

func PrepareCut(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(ColumnCutNames) || m <= 0 || k != 128 || len(a)%k != 0 || len(a)/k != m {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1:
		return Prepare(ColumnCutNames[id], a, m, k)
	case 2:
		lo, hi := 128, 0
		for i := range m {
			d := 0
			for _, x := range a[i*k : (i+1)*k] {
				d += int(x)
			}
			lo, hi = min(lo, d), max(hi, d)
		}
		if hi <= 5 {
			return indexpanel.PackCodeSlots(a, m, k)
		}
		if lo == hi {
			return indexpanel.PackDirect(a, m, k)
		}
		return Prepare("ones-or-csr", a, m, k)
	case 3:
		return indexpanel.Pack(a, m, k, indexpanel.Bytes)
	case 4, 5:
		return indexpanel.PackBinaryLUT(a, m, k, 4*(id-3))
	default:
		method := [...]indexpanel.CutMode{indexpanel.CutPath, indexpanel.CutPath, indexpanel.CutPlain,
			indexpanel.CutMean, indexpanel.CutMean, indexpanel.CutBound, indexpanel.CutRescue,
			indexpanel.CutRescue, indexpanel.CutUnion, indexpanel.CutBlocks}
		width := 3
		if id == 6 || id == 9 {
			width = 2
		}
		return indexpanel.PackCut(a, m, k, indexpanel.CutOptions{Mode: method[id-6], Width: width, GoOnly: id == 12})
	}
}
