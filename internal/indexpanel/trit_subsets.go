//go:build !armprobe || (maskprobe && tritprobe && code16probe && statesprobe)

package indexpanel

// TritMasks retains exactly two bits per ternary coefficient. In every
// byte, bits 0..3 select positive terms, bits 4..7 negative ones. The two
// sets are disjoint and refer to the same table of sixteen subset sums.
type TritMasks struct {
	data []byte
	half bool
}

func (p *TritMasks) Bytes() int        { return len(p.data) }
func (p *TritMasks) BackingBytes() int { return cap(p.data) }
func (p *TritMasks) WorkLen4() int {
	if p.half {
		return 512
	}
	return 1024
}

// PackTritMasks2 uses two consecutive right tables of 2 KiB each, with
// the first partial product held in the unused high half of the output.
func PackTritMasks2(a []int8, m, k int) (*TritMasks, error) {
	p, e := PackTritMasks(a, m, k)
	if e == nil {
		p.half = true
	}
	return p, e
}

func PackTritMasks(a []int8, m, k int) (*TritMasks, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != m*128 {
		return nil, ErrShape
	}
	p := &TritMasks{data: make([]byte, m*32)}
	for g := range p.data {
		x := (*[4]int8)(a[4*g:])
		var mask byte
		for j, v := range x {
			if uint8(v+1) > 2 {
				return nil, ErrShape
			}
			// Map 1 to bit 0 and -1 to bit 4 before the position shift.
			mask |= (uint8(v) & 1) << (j + int(uint8(v)>>7)*4)
		}
		p.data[g] = mask
	}
	return p, nil
}

// Mul4 expands only the right operand. The maximum sum of absolute
// products is 128*128, so each of four signed halfwords suffices.
func (p *TritMasks) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.data) == 0 || len(dst) != len(p.data)/8 || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.nativeMasks(dst, b, w) {
		if p.half {
			p.maskHalfGo(dst, b, w)
		} else {
			tritSubsetsGo(w, b)
			p.maskGo(dst, w)
		}
	}
	return nil
}

func tritSubsetsGo(w []uint32, b []int8) {
	for g := range len(b) / 16 {
		var d [4]uint64
		for j := range 4 {
			d[j] = codeInput(b, 4*g+j, false)
		}
		roundBlockGo(w[32*g:], 0, d[:], false)
	}
}

func (p *TritMasks) maskGo(dst []int32, w []uint32) {
	for i := range len(p.data) / 32 {
		var pos, neg uint64
		for j, x := range p.data[i*32 : i*32+32] {
			pos = roundAdd(pos, roundEntry(w, 16*j+int(x&15)), false)
			neg = roundAdd(neg, roundEntry(w, 16*j+int(x>>4)), false)
		}
		projectStore(dst[i*4:], roundAdd(pos, tritMinus(neg), false))
	}
}

func (p *TritMasks) maskHalfGo(dst []int32, b []int8, w []uint32) {
	m := len(p.data) / 32
	saved := dst[2*m:]
	for pass := range 2 {
		tritSubsetsGo(w, b[256*pass:256*(pass+1)])
		for i := range m {
			var pos, neg uint64
			left := 32*i + 16*pass
			for j, x := range p.data[left : left+16] {
				pos = roundAdd(pos, roundEntry(w, 16*j+int(x&15)), false)
				neg = roundAdd(neg, roundEntry(w, 16*j+int(x>>4)), false)
			}
			v := roundAdd(pos, tritMinus(neg), false)
			if pass == 0 {
				saved[2*i] = int32(v)
				saved[2*i+1] = int32(v >> 32)
			} else {
				// Read before writing. The first word still needed by the
				// next row is 2*m + 2*i + 2 >= 4*i + 4 for i < m.
				prev := uint64(uint32(saved[2*i])) | uint64(uint32(saved[2*i+1]))<<32
				projectStore(dst[4*i:], roundAdd(v, prev, false))
			}
		}
	}
}
