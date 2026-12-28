//go:build arm.6 && armprobe && pairs512probe && arborprobe && !purego

package indexpanel

// Each entry consumes an internal two-ended stream. Position zero
// of table holds the origin, followed by the positive IDs at +8.
//
//go:noescape
func pairsFourARM(dst *int32, src *byte, table *uint32, size int)

//go:noescape
func pairsSerialARM(dst *int32, src *byte, table *uint32, size int)

//go:noescape
func pairsHalfARM(dst *int32, src *byte, table *uint32, size int)

//go:noescape
func pairsTripleARM(dst *int32, src *byte, table *uint32, size int)

//go:noescape
func pairsTopARM(dst *int32, src *byte, table *uint32, size int)

//go:noescape
func pairsJoinARM(dst *int32, src *byte, table *uint32, size int)

//go:noescape
func pairsSaveARM(dst *int32, src *byte, table *uint32, size int)
