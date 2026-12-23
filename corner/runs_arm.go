//go:build arm.6 && !purego

package corner

import "unsafe"

const nativeVisits = true

// The run loop uses scaled indexing and one four-word load. Reject
// future layout changes at compile time.
var (
	_ [32]byte = [unsafe.Sizeof(WordSlot{})]byte{}
	_ [4]byte  = [unsafe.Offsetof(WordSlot{}.moment)]byte{}
	_ [8]byte  = [unsafe.Offsetof(WordSlot{}.at)]byte{}
	_ [12]byte = [unsafe.Offsetof(WordSlot{}.offset)]byte{}
	_ [24]byte = [unsafe.Offsetof(WordSlot{}.next)]byte{}
)

//go:noescape
func wordRun(dst *uint32, slots *WordSlot, first, list, at int, v, neg uint32)
