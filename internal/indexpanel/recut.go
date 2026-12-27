//go:build !armprobe || recutprobe

package indexpanel

// RecutMode selects which pairs of signed column-tree terms to combine.
// Shape is external. The leading byte selects the layout or the LUT8.
type RecutMode byte

const (
	RecutRaw RecutMode = iota
	RecutOnce
	RecutMany
	RecutThreeHits
	RecutTwo
	RecutThree
	RecutTwoGo
	RecutPage
	RecutUnitMany
	RecutUnitTwo
)

type RecutPlan struct {
	m, k     int
	data     []byte
	fallback *BinaryLUT
}

func (p *RecutPlan) Bytes() int {
	if p.fallback != nil {
		return 1 + p.fallback.Bytes()
	}
	return len(p.data)
}
func (p *RecutPlan) WorkLen4() int {
	if p.fallback != nil {
		return p.fallback.WorkLen4()
	}
	return 516
}
func (p *RecutPlan) Width() int {
	switch RecutMode(p.data[0] - 1) {
	case RecutTwo, RecutTwoGo, RecutUnitTwo:
		return 2
	case RecutThree:
		return 3
	}
	return 0
}
func (p *RecutPlan) countOffset() int {
	if RecutMode(p.data[0]-1) >= RecutUnitMany {
		return 1
	}
	return 1 + 2*p.k
}
func (p *RecutPlan) Rules() int {
	if p.fallback != nil {
		return 0
	}
	pos := p.countOffset()
	n := int(p.data[pos])
	if p.Width() != 0 {
		n += int(p.data[pos+1]) << 8
	}
	return n
}
func (p *RecutPlan) Encoded() bool { return p.fallback == nil }

// Store the root bit and list the signed IDs in increasing order.
// Stop if even the initial stream exceeds 16 bytes per row on average.
// An individual row may still contain all 127 transitions.
func (d *recutLearner) encode(t *cutTree, a []int8, m int) bool {
	d.at = make([]int, m)
	d.rows = make([]byte, 16*m)
	var y, pos, neg [128]byte
	off := 0
	for i := range m {
		row := a[i*t.k : (i+1)*t.k]
		for j, c := range t.col[:t.k] {
			y[j] = byte(row[c&127]) ^ (c >> 7)
		}
		n, s := 0, 0
		for j := 1; j < t.k; j++ {
			h := y[t.parent[j]]
			if y[j] != h {
				if h == 0 {
					pos[n] = byte(j)
					n++
				} else {
					neg[s] = byte(j) | 128
					s++
				}
			}
		}
		if off+1+n+s > len(d.rows) {
			return false
		}
		d.at[i] = off
		d.rows[off] = byte(n+s) | y[0]<<7
		off++
		off += copy(d.rows[off:], pos[:n])
		off += copy(d.rows[off:], neg[:s])
	}
	return true
}

func (d *recutLearner) emit(header int, paged bool) []byte {
	size := len(d.at) * d.width
	if d.width == 0 {
		for _, off := range d.at {
			size += int(d.rows[off]&127) + 1
		}
	}
	if paged {
		return d.pages(header, size)
	}
	image := make([]byte, header+size)
	out := image[header:]
	for _, off := range d.at {
		h := d.rows[off]
		n := int(h & 127)
		if d.width == 0 {
			out = out[copy(out, d.rows[off:off+n+1]):]
			continue
		}
		// All live IDs are distinct. Both representations of zero
		// are reserved, so endpoint order carries the root bit.
		row := out[:d.width]
		copy(row, d.rows[off+1:off+n+1])
		for j := 1; j < n; j++ {
			for z := j; z > 0 && row[z] > row[z-1]; z-- {
				row[z], row[z-1] = row[z-1], row[z]
			}
		}
		if h >= 128 {
			if n == 0 {
				row[d.width-1] = 128
			} else {
				row[0], row[d.width-1] = row[d.width-1], row[0]
			}
		}
		out = out[d.width:]
	}
	return image
}

// Stable partition inside a page of at most 256 outputs. A single byte
// stores the original row offset. A (root bit|length, count-1) header
// per group replaces the per-row header. There is no output copy.
func (d *recutLearner) pages(header, size int) []byte {
	groups := 0
	for base := 0; base < len(d.at); base += 256 {
		var seen [256]bool
		for _, off := range d.at[base:min(base+256, len(d.at))] {
			h := d.rows[off]
			if !seen[h] {
				seen[h] = true
				groups++
			}
		}
	}
	img := make([]byte, header+size+2*groups)
	next := header
	for base := 0; base < len(d.at); base += 256 {
		var counts, at [256]int
		slice := d.at[base:min(base+256, len(d.at))]
		for _, off := range slice {
			counts[d.rows[off]]++
		}
		for h, c := range counts {
			if c == 0 {
				continue
			}
			img[next], img[next+1] = byte(h), byte(c-1)
			at[h] = next + 2
			next += 2 + c*(1+(h&127))
		}
		for i, off := range slice {
			h := d.rows[off]
			n := int(h & 127)
			start := at[h]
			img[start] = byte(i)
			copy(img[start+1:], d.rows[off+1:off+1+n])
			at[h] += n + 1
		}
	}
	return img
}

// Layout: control, k signed columns, k parents, rule count (one byte or
// two little-endian bytes for fixed widths), three bytes per rule, rows.
func PackRecut(a []int8, m, k int, mode RecutMode) (*RecutPlan, error) {
	if m <= 0 || m > int(^uint(0)>>1)/128 || uint64(m) > 1<<32-1 || k < 1 || k > 128 || len(a) != m*k || mode > RecutUnitTwo {
		return nil, ErrShape
	}
	for _, x := range a {
		if uint8(x) > 1 {
			return nil, ErrShape
		}
	}
	p := &RecutPlan{m: m, k: k}
	var t cutTree
	d := recutLearner{floor: 4, limit: 255}
	switch mode {
	case RecutRaw:
		d.limit = 0
	case RecutOnce:
		d.one = true
	case RecutThreeHits:
		d.floor = 3
	case RecutTwo, RecutThree, RecutTwoGo, RecutUnitTwo:
		d.floor, d.width, d.limit = 1, 2, 512
		if mode == RecutThree {
			d.width = 3
		}
	}
	prefix := 1
	var ready bool
	if mode >= RecutUnitMany {
		ready = d.units(a, m, k)
	} else {
		prefix += 2 * k
		t = cutMST(a, m, k, true)
		ready = d.encode(&t, a, m)
	}
	if ready {
		program, ok := d.learn()
		if ok {
			header := prefix + 1
			if d.width > 0 {
				header++
			}
			p.data = d.emit(header+len(program), mode == RecutPage)
			p.data[0] = byte(mode) + 1
			if prefix != 1 {
				copy(p.data[1:], t.col[:k])
				copy(p.data[1+k:], t.parent[:k])
			}
			p.data[prefix] = byte(len(program) / 3)
			if d.width > 0 {
				p.data[prefix+1] = byte((len(program) / 3) >> 8)
			}
			copy(p.data[header:], program)
			return p, nil
		}
	}
	f, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	p.data = []byte{0}
	p.fallback = f
	return p, nil
}
