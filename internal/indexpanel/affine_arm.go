//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func affineScatterARM(w *uint32, b *int8, z *byte, count int) (lo, hi uint32)

//go:noescape
func affineWalshARM(data *uint32, n int, lo, hi, plus uint32)

func affineFinishNative(w []uint32, b []int8, z []byte, n, neg int, plus bool) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	var lo, hi, mode uint32
	if neg > 0 {
		lo, hi = affineScatterARM(&w[0], &b[0], &z[0], neg)
	}
	if plus {
		mode = 1
	}
	affineWalshARM(&w[0], n, lo, hi, mode)
	return true
}
