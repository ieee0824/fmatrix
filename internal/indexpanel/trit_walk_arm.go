//go:build arm.6 && !purego && (!armprobe || walkprobe)

package indexpanel

// tritWalkARM uses 81*groups entries of 8 bytes each (groups = 32, 6 or 3).
// dst, a and b are word aligned, w is 8-byte aligned, no buffers overlap.
// The caller supplies positive m and the checked, row-major 32-byte encoding
// for this particular value of groups. An arbitrary byte may leave the table.
//
//go:noescape
func tritWalkARM(dst *int32, a *byte, b *int8, w *uint32, m, groups int)
