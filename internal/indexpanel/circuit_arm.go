//go:build arm.6 && armprobe && circuitprobe && overlapprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func circuitLastARM(dst *int32, data *byte, w *uint32, n int)

//go:noescape
func circuitTailARM(dst *int32, data *byte, w *uint32, n int)

//go:noescape
func circuitBothARM(dst *int32, data *byte, w *uint32, n int)

//go:noescape
func circuitLeadARM(dst *int32, data *byte, w *uint32, n int)

//go:noescape
func circuitChainARM(dst *int32, data *byte, w *uint32, n int)

//go:noescape
func circuitRingARM(dst *int32, data *byte, w *uint32, n int)

//go:noescape
func circuitPipeARM(dst *int32, data *byte, w *uint32, n int)

func (p *Circuit) nativeCircuit(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 || uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	d, s, t, n := &dst[0], &p.data[0], &w[0], len(p.data)
	overlapTableARM(t, &b[0])
	switch p.mode {
	case CircuitStagger:
		overlapStaggerARM(d, s, t, n)
	case CircuitLast:
		circuitLastARM(d, s, t, n)
	case CircuitTail:
		circuitTailARM(d, s, t, n)
	case CircuitBoth:
		circuitBothARM(d, s, t, n)
	case CircuitLead:
		circuitLeadARM(d, s, t, n)
	case CircuitChain:
		circuitChainARM(d, s, t, n)
	case CircuitRing:
		circuitRingARM(d, s, t, n)
	case CircuitPipe:
		circuitPipeARM(d, s, t, n)
	}
	return true
}
