//go:build arm.6 && armprobe && arborprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func arborCenterARM(w, bias *uint32, b *int8, flip *byte)

//go:noescape
func arborPairsARM(w, out *uint32, pairs *byte, n int)

//go:noescape
func arborBiasARM(dst *int32, src *byte, w, bias *uint32, m int)

//go:noescape
func arborSizesARM(dst *int32, src *byte, w *uint32, book *byte, m int)

func (p *Arbor) nativeArbor(dst []int32, b []int8, w []uint32, pairs, flip, book, rows []byte, mode ArborMode) bool {
	if p.k != 128 || uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	base := &w[0]
	if mode == ArborCenter {
		arborCenterARM(base, &w[256+len(pairs)], &b[0], &flip[0])
	} else {
		altTableARM(base, base, &b[0], 128, int(AltSingle))
	}
	if len(pairs) > 0 {
		arborPairsARM(base, &w[256], &pairs[0], len(pairs)/2)
	}
	switch mode {
	case ArborTree, ArborHybrid:
		altSplitARM(&dst[0], &rows[0], base, p.m)
	case ArborPositive:
		altDualARM(&dst[0], &rows[0], base, base, p.m)
	case ArborCenter:
		arborBiasARM(&dst[0], &rows[0], base, &w[256+len(pairs)], p.m)
	case ArborNarrow:
		arborSizesARM(&dst[0], &rows[0], base, nil, p.m)
	case ArborLengths:
		arborSizesARM(&dst[0], &rows[0], base, &book[0], p.m)
	}
	return true
}
