//go:build arm.6 && armprobe && positionprobe && pairs512probe && !purego

package indexpanel

// Same internal PairsTop stream as pairsTopARM, including the position
// in bits 24..31 for one- and two-term rows.
//
//go:noescape
func pairsRotate3ARM(dst *int32, src *byte, table *uint32, size int)
