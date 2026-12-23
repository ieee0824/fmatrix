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

var (
	_ [24]byte = [unsafe.Sizeof(ScaledSlot{})]byte{}
	_ [0]byte  = [unsafe.Offsetof(ScaledSlot{}.next)]byte{}
	_ [4]byte  = [unsafe.Offsetof(ScaledSlot{}.at)]byte{}
	_ [8]byte  = [unsafe.Offsetof(ScaledSlot{}.offset)]byte{}
	_ [12]byte = [unsafe.Offsetof(ScaledSlot{}.data)]byte{}
	_ [16]byte = [unsafe.Offsetof(ScaledSlot{}.high)]byte{}
)

//go:noescape
func halfRun(dst *uint32, slots *ScaledSlot, first, at int, pair uint32)

//go:noescape
func scaleRun(dst *uint32, slots *ScaledSlot, first, at int, v, neg uint32)
