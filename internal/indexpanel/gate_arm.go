//go:build arm.6 && armprobe && gateprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func gateShadowARM(dst *int32, src *byte, table, bias *uint32, size int)

//go:noescape
func gateFlagsARM(dst *int32, src *byte, table, bias *uint32, size int)

//go:noescape
func gatePullARM(dst *int32, src *byte, table, bias *uint32, size int)

var gateScans = [...]func(*int32, *byte, *uint32, *uint32, int){
	gateShadowARM, gateFlagsARM, gatePullARM,
}

type GateTail struct {
	*Quads
	scan func(*int32, *byte, *uint32, *uint32, int)
}

// Fix the function at preparation. All three modes use the same Go
// caller, byte stream, table shape, and assembler loop displacement.
func NewGateTail(p *Quads, kind int) (*GateTail, error) {
	if p == nil || p.mode != QuadsPrime || kind < 0 || kind >= len(gateScans) {
		return nil, ErrShape
	}
	return &GateTail{p, gateScans[kind]}, nil
}

func (p *GateTail) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.Quads == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
		p.quadsGo(dst, b, w)
		return nil
	}
	n := 2 * int(p.data[0])
	base, bias := &w[0], &w[256+n]
	arborCenterARM(base, bias, &b[0], &p.data[1+n])
	if n > 0 {
		arborPairsARM(base, &w[256], &p.data[1], n/2)
	}
	x := p.data[p.start:]
	p.scan(&dst[0], &x[0], base, bias, len(x))
	return nil
}
