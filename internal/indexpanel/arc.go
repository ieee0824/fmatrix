//go:build !armprobe || usedprobe

package indexpanel

// ArcRows preserves the original order in 16-row blocks. A complete
// block uses 48 bytes if its first positions have a common arc of the
// chosen width, 52 otherwise. The partial block uses 26 bits per row.
type ArcRows struct {
	index    arcIndex
	data     []byte
	m, width int
}

const arcShort = uint64(1) << 63

func (p *ArcRows) Bytes() int    { return len(p.data) + 2048 }
func (p *ArcRows) WorkLen4() int { return 2 * 3124 }

func arcOrigin(x *[16]byte) (int, int) {
	lo, hi, id := 0, 0, 0
	for i, c := range x {
		dist := ((int(c) - int(x[0]) + 64) & 127) - 64
		if dist < lo {
			lo, id = dist, i
		}
		hi = max(hi, dist)
	}
	return id, hi - lo + 1
}

type arcWriter struct {
	buf []byte
	pos int
}

// Fields are packed from the least significant bit. buf starts zeroed.
func (w *arcWriter) put(x uint64, n int) {
	for n > 0 {
		b := w.pos & 7
		bits := min(n, 8-b)
		w.buf[w.pos>>3] |= byte(x&((1<<bits)-1)) << b
		w.pos += bits
		x >>= bits
		n -= bits
	}
}

func (w *arcWriter) block(x *[16]byte, r *[16]uint32, width int) {
	id, span := arcOrigin(x)
	short := span <= width
	origin := x[id]
	var d [16]byte
	if short {
		for i, v := range x {
			d[i] = (v - origin) & 127
		}
	}
	var h, p, q uint64
	if short && width == 25 {
		p, q = arcPair(&d)
		h = p >> 33
		for i := 15; i > 0; i-- {
			h = h*15 + uint64(r[i]>>15)
		}
		h |= uint64(r[0]>>15&3) << 61
	} else {
		for i := 15; i >= 0; i-- {
			h = h*15 + uint64(r[i]>>15)
		}
	}
	if short {
		h |= arcShort
	}
	w.put(h, 64)
	for _, v := range r {
		w.put(uint64(v&32767), 15)
	}
	if !short {
		for _, v := range x {
			w.put(uint64(v), 7)
		}
		return
	}
	if width == 25 {
		w.put(uint64(r[0]>>17), 2)
		w.put(uint64(origin), 7)
		w.put(p&arcLow33, 33)
		w.put(q, 38)
		return
	}
	w.put(uint64(origin), 7)
	w.put(uint64(id), 4)
	copy(d[id:], d[id+1:])
	var v uint64
	for i := 4; i >= 0; i-- {
		v = 24*v + uint64(d[i])
	}
	w.put(v, 23)
	v = 0
	for i := 14; i >= 5; i-- {
		v = 24*v + uint64(d[i])
	}
	w.put(v, 46)
}

// PackArc constructs the decoding table and allocates the exact number
// of stored bytes. Width 24 uses a simple anchor; 25 ranks the first zero.
func PackArc(cols []byte, m, k, d, width int) (*ArcRows, error) {
	if (width != 24 && width != 25) || k != 128 || d != 16 || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	var x [16]byte
	n := 52*(m/16) + (26*(m%16)+7)/8
	for i := range m {
		a, _, ok := foldMask((*[16]byte)(cols[16*i:]))
		if !ok {
			return nil, ErrShape
		}
		x[i%16] = byte(a)
		if i%16 == 15 {
			if _, span := arcOrigin(&x); span <= width {
				n -= 4
			}
		}
	}
	p := &ArcRows{data: make([]byte, n), m: m, width: width}
	var e arcEncoder
	p.index.init(&e)
	w := arcWriter{buf: p.data}
	var r [16]uint32
	for i := range m {
		a, mask, _ := foldMask((*[16]byte)(cols[16*i:]))
		v := e.rank(&p.index, mask)
		if i >= m-m%16 {
			w.put(uint64(v)|uint64(a)<<19, 26)
			continue
		}
		x[i%16], r[i%16] = byte(a), v
		if i%16 == 15 {
			w.block(&x, &r, width)
		}
	}
	return p, nil
}

func arcRead4(c []byte) uint32 {
	_ = c[3]
	return uint32(c[0]) | uint32(c[1])<<8 | uint32(c[2])<<16 | uint32(c[3])<<24
}
func arcRead8(c []byte) uint64 { return uint64(arcRead4(c)) | uint64(arcRead4(c[4:]))<<32 }

// Split the radix tree one level at a time, instead of carrying the
// quotient through sixteen serial divisions. 15^8 fits in uint32.
func arcHigh(h uint64, digits *[16]byte) {
	for i, v := range [2]uint32{uint32(h % 2562890625), uint32(h / 2562890625)} {
		for j, u := range [2]uint32{v % 50625, v / 50625} {
			for k, t := range [2]uint32{u % 225, u / 225} {
				at := 8*i + 4*j + 2*k
				digits[at] = byte(t % 15)
				digits[at+1] = byte(t / 15)
			}
		}
	}
}

func arcStarts(c []byte, h uint64, width int, x, hi *[16]byte) int {
	v := arcRead8(c[38:])
	last := arcRead8(c[40:])
	if h&arcShort == 0 {
		arcHigh(h, hi)
		last = arcRead8(c[44:]) >> 8
		for j := range 8 {
			x[j], x[j+8] = byte(v>>(7*j))&127, byte(last>>(7*j))&127
		}
		return 52
	}
	if width == 25 {
		arcHigh(h&arcLow61, hi)
		p := uint64(hi[15])<<33 | ((v >> 9) & arcLow33)
		copy(hi[1:], hi[:15])
		hi[0] = byte(h>>61&3) | byte(v&3)<<2
		arcUnpair(x, p, last>>26)
		origin := byte(v>>2) & 127
		for i := range x {
			x[i] = (x[i] + origin) & 127
		}
		return 48
	}
	arcHigh(h&^arcShort, hi)
	id := int(v>>7) & 15
	origin := byte(v) & 127
	a, b := uint32(v>>11)&0x7fffff, last>>18
	for group, part := range [3]uint32{a, uint32(b % 7962624), uint32(b / 7962624)} {
		for i := range 5 {
			x[5*group+i] = (origin + byte(part%24)) & 127
			part /= 24
		}
	}
	copy(x[id+1:], x[id:15])
	x[id] = origin
	return 48
}

func (p *ArcRows) decode(c []byte, n int, words *[16]uint32) int {
	if n < 16 {
		for i := range n {
			v := arcRead4(c[26*i/8:]) >> (26 * i % 8)
			words[i] = stride7Code(int(v>>19&127), p.index.mask(v&0x7ffff))
		}
		return (26*n + 7) / 8
	}
	var x, hi [16]byte
	nb := arcStarts(c, arcRead8(c), p.width, &x, &hi)
	for i := range 16 {
		v := (arcRead4(c[8+15*i/8:])>>(15*i%8))&0x7fff | uint32(hi[i])<<15
		words[i] = stride7Code(int(x[i]), p.index.mask(v))
	}
	return nb
}

func (p *ArcRows) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	var words [16]uint32
	q := Offsets{words: words[:], mode: Stride7}
	native := quotaNative(b, w)
	q.fill(w, b, native)
	buf := p.data
	for at := 0; at < p.m; at += 16 {
		n := min(16, p.m-at)
		buf = buf[p.decode(buf, n, &words):]
		if native {
			strideRows(&dst[4*at], &words[0], &w[0], n, Stride7)
			continue
		}
		for i := range n {
			ids, _ := q.ranks(i)
			for j := range 4 {
				var sum int32
				for _, v := range ids[:4] {
					sum += int32(int16(w[2*v+j/2] >> (16 * (j & 1))))
				}
				dst[4*(at+i)+j] = sum
			}
		}
	}
	return nil
}
