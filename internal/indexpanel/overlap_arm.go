//go:build arm.6 && armprobe && overlapprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func overlapTableARM(w *uint32, b *int8)

//go:noescape
func overlapSeparateARM(dst *int32, data *byte, w *uint32, n int)

//go:noescape
func overlapBookARM(dst *int32, data *byte, w *uint32, n int, book *byte)

//go:noescape
func overlapNineARM(dst *int32, data *byte, w *uint32, n int)

//go:noescape
func overlapStaggerARM(dst *int32, data *byte, w *uint32, n int)

//go:noescape
func overlapEndpointARM(dst *int32, data *byte, w *uint32, n int)

func (p *SignedWindow) nativeWindow(dst []int32, b []int8, w []uint32, data, book []byte) bool {
	if p.k != 128 || uintptr(unsafe.Pointer(&data[0]))&3 != 0 || uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	d, s, t, n := &dst[0], &data[0], &w[0], len(data)
	if p.mode < WindowNine {
		altTableARM(t, t, &b[0], 128, int(AltSplit))
		if len(book) == 0 {
			overlapSeparateARM(d, s, t, n)
		} else {
			overlapBookARM(d, s, t, n, &book[0])
		}
		return true
	}
	overlapTableARM(t, &b[0])
	switch p.mode {
	case WindowNine:
		overlapNineARM(d, s, t, n)
	case WindowStagger:
		overlapStaggerARM(d, s, t, n)
	case WindowEndpoint:
		overlapEndpointARM(d, s, t, n)
	}
	return true
}
