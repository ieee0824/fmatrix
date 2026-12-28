//go:build arm.6 && !purego && (!armprobe || tritprobe)

package indexpanel

// tritRouteARM expects a validated signed or wide path after the 2-byte
// representative count. src is halfword aligned and has n > 0 jumps at its
// high end. The first representative resets the accumulator. Each position
// is a 13-bit output row, optionally followed by copies. Only dst is written.
//
//go:noescape
func tritRouteARM(dst *int32, src *byte, table *uint32, size, n int)
