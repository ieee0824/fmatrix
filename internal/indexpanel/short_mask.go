//go:build !armprobe || holesprobe

package indexpanel

// ShortMask uses only the known degree, with a native scan for 20..22
// active columns. The last bit is implicit and each row occupies 3 bytes.
type ShortMask struct {
	active, data []byte
	m, k, g      int
}

func PackShortMask(cols []byte, m, k, g int) (*ShortMask, error) {
	if g < 2 || g > 4 {
		return nil, ErrShape
	}
	active, index, err := activeMap(cols, m, k, 16, 22)
	if err != nil || len(active) < 20 {
		return nil, ErrShape
	}
	p := &ShortMask{active: active, data: make([]byte, m*3), m: m, k: k, g: g}
	keep := uint32(1)<<(len(active)-1) - 1
	for i := range m {
		var mask uint32
		for _, x := range cols[i*16 : i*16+16] {
			mask |= 1 << index[x]
		}
		mask &= keep
		p.data[3*i] = byte(mask)
		p.data[3*i+1] = byte(mask >> 8)
		p.data[3*i+2] = byte(mask >> 16)
	}
	return p, nil
}

func (p *ShortMask) Bytes() int { return len(p.active) + len(p.data) }
func (p *ShortMask) WorkLen4() int {
	q := len(p.active) - 1
	return 2 * ((p.g + q%p.g) << (q / p.g))
}

func (p *ShortMask) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(b) != p.k*4 || len(dst) != p.m*4 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	return degreeScan(dst, b, w, p.active, p.data, p.m, p.g, 3)
}
