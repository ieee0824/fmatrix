//go:build !armprobe

package indexpanel

// UniqueHoles costs a second table holding one actual product per
// distinct left row. A single index then reproduces the original order.
type UniqueHoles struct {
	base     *Holes
	codes    []byte
	m, width int
}

func PackUniqueHoles(cols []byte, m, k int) (*UniqueHoles, error) {
	p, err := PackHoles(cols, m, k, false)
	if err != nil {
		return nil, err
	}
	ids := make(map[uint32]int)
	values := make([]uint32, m)
	distinct := make([]byte, 0, len(p.data))
	for i := range m {
		a, b := p.row(i)
		key := uint32(a) | uint32(b)<<16
		index, ok := ids[key]
		if !ok {
			index = len(ids)
			ids[key] = index
			distinct = append(distinct, p.data[i*p.stride:(i+1)*p.stride]...)
		}
		values[i] = uint32(index)
	}
	p.m = len(ids)
	p.data = make([]byte, len(distinct))
	copy(p.data, distinct)
	width := 2
	if p.m > 65536 {
		width = 3
	}
	codes := make([]byte, m*width)
	for i, x := range values {
		codes[width*i] = byte(x)
		codes[width*i+1] = byte(x >> 8)
		if width == 3 {
			codes[width*i+2] = byte(x >> 16)
		}
	}
	return &UniqueHoles{p, codes, m, width}, nil
}
func (p *UniqueHoles) Bytes() int    { return p.base.Bytes() + len(p.codes) }
func (p *UniqueHoles) WorkLen4() int { return p.base.WorkLen4() + 2*p.base.m }
func (p *UniqueHoles) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.base == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 4*p.base.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	q := p.base
	boundary := q.WorkLen4()
	table, products := w[:boundary], w[boundary:p.WorkLen4()]
	q.laneTable(b, table)
	if uniqueNative(dst, table, products, p) {
		return nil
	}
	for i := 0; i < q.m; i++ {
		a, b := q.row(i)
		x, y := roundEntry(table, a), roundEntry(table, b)
		var out uint64
		for j := range 4 {
			v := (int32(int16(x)) + int32(int16(y))) >> 1
			out |= uint64(uint16(v)) << (16 * j)
			x >>= 16
			y >>= 16
		}
		putRoundEntry(products, i, out)
	}
	for i := 0; i < p.m; i++ {
		v := p.codes[i*p.width : (i+1)*p.width]
		id := int(v[0]) + int(v[1])<<8
		if p.width == 3 {
			id += int(v[2]) << 16
		}
		projectStore(dst[i*4:], roundEntry(products, id))
	}
	return nil
}
