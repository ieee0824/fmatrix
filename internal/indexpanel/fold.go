//go:build !armprobe || rivalprobe

package indexpanel

// Fold stores local rows as q-1 consecutive block sums and one
// outer sum. The latter combines both ends of the support when it
// straddles q+1 blocks. Rank6 stores the same four ranks explicitly.
type Fold struct {
	codes  []uint16
	desc   []uint64
	reads  int // 0 denotes ordinary eight-column blocks
	stride int
}

type foldBlock struct {
	start, width, base, k int
	middle                [4]int
	tag, extra            int
}

type foldLayout struct {
	block    [24]foldBlock
	n, total int
}

func foldExtra(k int) int {
	if k < 2 {
		return 0
	}
	return ((k - 2) << (k - 1)) + 1
}

// For each q there are only two possible middle widths. Move the
// long masks to the front except for one extra bit on the last
// middle mask, which the descriptor represents. The low 25 bits
// are then at fixed offsets across every row of the plan.
func foldWidths(q int) (w [5]int, lane int) {
	switch q {
	case 3:
		return [5]int{9, 9, 7}, 14
	case 4:
		return [5]int{7, 7, 6, 5}, 12
	default:
		return [5]int{6, 5, 5, 5, 4}, 11
	}
}

func (l *foldLayout) init(q int, encode bool) {
	l.n = 5*q - 1
	if q == 0 {
		l.n = 16
	}
	offset := 0
	for i := 0; i < l.n; i++ {
		r := &l.block[i]
		r.start = 128 * i / l.n
		r.width = 128*(i+1)/l.n - r.start
		r.base = offset
		r.k = 0
		if q != 0 {
			r.k = 24 - (128*(i+q)/l.n - 128*(i+1)/l.n)
		}
		offset += (1 << r.width) + foldExtra(r.k)
	}
	l.total = offset
	if !encode || q == 0 {
		return
	}
	w, _ := foldWidths(q)
	tags := 0
	for i := 0; i < l.n; i++ {
		r := &l.block[i]
		for j := 0; j < q-1; j++ {
			r.middle[j] = (i + 1 + j) % l.n
		}
		for j := 0; j < q-2; j++ {
			h := j
			for l.block[r.middle[h]].width != w[j] {
				h++
			}
			r.middle[j], r.middle[h] = r.middle[h], r.middle[j]
		}
		r.extra = l.block[r.middle[q-2]].width - w[q-2]
		r.tag = tags
		nonzero := (1 << r.width) - 1 + foldExtra(r.k)
		tags += ((nonzero + (1 << w[q-1]) - 1) >> w[q-1]) << r.extra
	}
}

// The only gap of size at least 105 crosses the cut immediately
// before the first selected position. Return its relative support.
func foldMask(row *[16]byte) (int, uint32, bool) {
	x := int(row[0])
	if int(row[15])-x > 23 {
		j := 1
		for j < 16 && int(row[j])-int(row[j-1]) < 105 {
			j++
		}
		if j == 16 {
			return 0, 0, false
		}
		x = int(row[j])
	}
	var mask uint32
	for _, v := range row {
		mask |= 1 << ((int(v) - x) & 127)
	}
	return x, mask, true
}

// Masks in a block start at zero. The one-based outer index first
// uses the nonzero masks, then the two-ended sums ordered by a,
// remaining head bits and nonempty tail.
func foldOuter(r *foldBlock, a, head, tail int) int {
	if tail == 0 {
		return head
	}
	k := r.k
	before := ((a - 1) << (k - 1)) - (1 << (a - 1)) + 1
	rest := head >> (r.width - a + 1)
	return (1 << r.width) - 1 + before + rest*((1<<(k-a))-1) + tail
}

func (l *foldLayout) encode(q, x int, mask uint32, desc []uint64) uint64 {
	if q == 0 {
		return uint64(mask) | uint64(x)<<24
	}
	block := ((x+1)*l.n - 1) >> 7
	r := &l.block[block]
	var masks [4]int
	v := uint64(mask) << (x - r.start)
	head := int(v) & ((1 << r.width) - 1)
	v >>= r.width
	for j := 1; j < q; j++ {
		width := l.block[(block+j)%l.n].width
		masks[j-1] = int(v) & ((1 << width) - 1)
		v >>= width
	}
	outer := foldOuter(r, r.start+r.width-x, head, int(v))
	if len(desc) == 0 {
		code := uint64(r.base+outer) << 36
		for j := range 3 {
			code |= uint64(l.block[(block+j+1)%l.n].base+masks[j]) << (12 * j)
		}
		return code
	}
	w, lane := foldWidths(q)
	bits, code, base, tag := 0, uint32(0), uint64(0), r.tag
	for j := 0; j < q-1; j++ {
		pos := r.middle[j]
		u := masks[(pos+l.n-block-1)%l.n]
		hi := u >> w[j] // only nonzero on the last middle mask
		tag += hi
		base |= uint64(l.block[pos].base+(hi<<w[j])) << (lane * j)
		code |= uint32(u&((1<<w[j])-1)) << bits
		bits += w[j]
	}
	u := outer - 1
	j := q - 1
	top := u >> w[j]
	tag += top << r.extra
	base |= uint64(r.base+1+(top<<w[j])) << (lane * j)
	code |= uint32(u&((1<<w[j])-1)) << bits
	desc[tag] = base
	return uint64(code | uint32(tag)<<25)
}

// PackFold uses four bytes per row for q=3,4,5. Set direct for
// six-byte absolute indices (q=4), or use q=0 with direct=false
// for the ordinary 16 blocks of width eight and four reads.
func PackFold(cols []byte, m, k, d, q int, direct bool) (*Fold, error) {
	if k != 128 || d != 16 || (q != 0 && (q < 3 || q > 5)) || (direct && q != 4) || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	var l foldLayout
	l.init(q, !direct)
	p := &Fold{reads: q, stride: 2}
	if direct {
		p.stride = 3
	} else if q != 0 {
		p.desc = make([]uint64, 128)
	}
	p.codes = make([]uint16, m*p.stride)
	for i := range m {
		x, mask, ok := foldMask((*[16]byte)(cols[16*i:]))
		if !ok {
			return nil, ErrShape
		}
		v := l.encode(q, x, mask, p.desc)
		c := p.codes[p.stride*i:]
		c[0], c[1] = uint16(v), uint16(v>>16)
		if direct {
			c[2] = uint16(v >> 32)
		}
	}
	return p, nil
}

func (p *Fold) Bytes() int { return len(p.codes)*2 + len(p.desc)*8 }
func (p *Fold) WorkLen4() int {
	switch p.reads {
	case 3:
		return 2 * 9678
	case 4:
		return 2 * 2387
	case 5:
		return 2 * 1112
	default:
		return 2 * 4096
	}
}

func (p *Fold) ranks(c []uint16) (ids [5]int) {
	v := uint32(c[0]) | uint32(c[1])<<16
	if p.reads == 0 {
		x := v >> 24
		masks := (v & 0xffffff) << (x & 7)
		for j := range 4 {
			ids[j] = ((int(x>>3)+j)&15)<<8 | int(masks>>(j*8)&255)
		}
		return
	}
	if p.stride == 3 {
		x := uint64(v) | uint64(c[2])<<32
		for j := range 4 {
			ids[j] = int(x >> (12 * j) & 4095)
		}
		return
	}
	desc := p.desc[v>>25]
	w, lane := foldWidths(p.reads)
	for j := range p.reads {
		ids[j] = int(desc&((1<<lane)-1)) + int(v&((1<<w[j])-1))
		v >>= w[j]
		desc >>= lane
	}
	return
}
