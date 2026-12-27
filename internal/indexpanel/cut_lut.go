//go:build !armprobe || cutsprobe

package indexpanel

// BinaryLUT is a conventional sum-of-subsets control. The same bit-packed
// left bytes are used for both widths. E.g. at k=128, width 4 requires
// 32 tables of 16 entries and width 8 uses 16 tables of 256 entries.
type BinaryLUT struct {
	m, k, width int
	rows        []byte
}

func PackBinaryLUT(a []int8, m, k, width int) (*BinaryLUT, error) {
	if k < 1 || k > 128 || m <= 0 || m > int(^uint(0)>>1)/32 || m > len(a)/k || len(a) != m*k ||
		(width != 4 && width != 8) {
		return nil, ErrShape
	}
	stride := (k + 7) / 8
	p := &BinaryLUT{m, k, width, make([]byte, m*stride)}
	for i := range m {
		for j, b := range a[i*k : (i+1)*k] {
			if uint8(b) > 1 {
				return nil, ErrShape
			}
			p.rows[i*stride+j/8] |= byte(b) << (j & 7)
		}
	}
	return p, nil
}
func (p *BinaryLUT) Bytes() int    { return len(p.rows) }
func (p *BinaryLUT) WorkLen4() int { return 2 * ((p.k + p.width - 1) / p.width) << p.width }

func (p *BinaryLUT) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.rows) == 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	groups := (p.k + p.width - 1) / p.width
	for group := range groups {
		var terms [8]uint64
		for d := 0; d < p.width && group*p.width+d < p.k; d++ {
			terms[d] = codeInput(b, group*p.width+d, false)
		}
		roundBlockGo(w[(2*group)<<p.width:], 0, terms[:p.width], false)
	}
	if p.k == 128 && cutLUTNative(dst, w, p.rows, p.width) {
		return nil
	}
	stride := (p.k + 7) / 8
	for i := range p.m {
		var value uint64
		row := p.rows[stride*i : stride*(i+1)]
		for j := range groups {
			id := 0
			if p.width == 8 {
				id = int(row[j])
			} else {
				id = int(row[j/2]>>((j&1)*4)) & 15
			}
			value = roundAdd(value, roundEntry(w, (j<<p.width)+id), false)
		}
		projectStore(dst[4*i:], value)
	}
	return nil
}
