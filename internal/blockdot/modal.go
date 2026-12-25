//go:build chainbench || armprobe

package blockdot

import "math"

// Modal4 groups at most one repeated nonzero coefficient per row segment.
// It uses a single 32-bit header and the same 16-bit indices as CSR3.
// The order within a segment is common indices, then individual indices.
// Only the latter need coefficients. A long mixed segment stores its
// common value at the front of the coefficient stream.
type Modal4 struct {
	m, k    int
	headers []uint32
	col     []uint16
	val     []int8
}

type ModalRule int

const (
	ModalBytes  ModalRule = iota // Minimum byte count, even for a single item.
	ModalFour                    // Skip short common lists in mixed rows.
	ModalDirect                  // Control: store every value explicitly.
)

func (p *Modal4) Bytes() int    { return 4*len(p.headers) + 2*len(p.col) + len(p.val) }
func (p *Modal4) WorkLen4() int { return 0 }

// Positive counts c,e with c+e <= 65536 map to an unordered pair of
// distinct endpoints e-1 and e+c-1. Store one endpoint and the shorter
// circular arc. The distance is 1..32768. A half turn starts at e-1.
func modalPair(c, e int) uint32 {
	u, d := e-1, c
	if d > csrWidth/2 {
		u += c
		d = csrWidth - c
	}
	return 0x80000000 | uint32(d-1)<<16 | uint32(u)
}

func modalCounts(h uint32) (c, e int) {
	u := int(uint16(h))
	d := int(h>>16&32767) + 1
	w := (u + d) & 65535
	if u > w {
		u, w = w, u
	}
	return w - u, u + 1
}

func modalTag(v int8, c, e int) uint32 {
	if c == 0 {
		if e == csrWidth {
			return 1 << 24
		}
		return uint32(e)
	}
	code := uint32(uint8(v)) << 16
	if e == 0 {
		return code | uint32(c-1)
	}
	if c < 128 {
		return code | uint32(c)<<24 | uint32(e)
	}
	if c == 128 {
		// Reclaim an unused direct tag or a short, non-wrapping arc.
		b := uint32(uint8(v))
		if b < 128 {
			return b<<24 | uint32(e)
		}
		return 0x80000000 | (b-128)<<16 | uint32(e-1)
	}
	return modalPair(c, e)
}

// The value in a long header is supplied by the value stream.
func modalDecode(h uint32) (v int8, c, e int) {
	if h>>31 != 0 {
		if h>>16 < 0x8080 && uint16(h) < 65408 {
			return int8(uint8(h>>16) | 128), 128, 1 + int(uint16(h))
		}
		c, e = modalCounts(h)
		return 0, c, e
	}
	v = int8(h >> 16)
	c, e = int(h>>24), int(uint16(h))
	if v == 0 {
		if c > 0 && e > 0 {
			return int8(c), 128, e
		}
		return 0, 0, e + c*csrWidth
	}
	if c == 0 {
		return v, e + 1, 0
	}
	return v, c, e
}

func modalChoose(row []int8, rule ModalRule) (value int8, c, e int) {
	z := 0
	if rule == ModalDirect {
		return 0, 0, scalarNonzero(row)
	}
	var counts [256]uint32
	for _, v := range row {
		if v != 0 {
			z++
			b := uint8(v)
			counts[b]++
			x := int(counts[b])
			if x > c || x == c && b < uint8(value) {
				value, c = v, x
			}
		}
	}
	if rule == ModalFour && c < 4 && c < z {
		return 0, 0, z
	}
	return value, c, z - c
}

// PackModal4 needs no sorting or dense copy. Two passes over the
// original matrix suffice. A header retains each decision for pass two.
func PackModal4(src []int8, m, k int, rule ModalRule) (*Modal4, error) {
	if !panelShape(m, k) || k > math.MaxInt32/(128*128) || len(src)/k != m || len(src)%k != 0 ||
		rule < ModalBytes || rule > ModalDirect {
		return nil, ErrShape
	}
	g := 1 + (k-1)/csrWidth
	if m > (math.MaxInt/4)/g || len(src) > (math.MaxInt-4*m*g)/3 {
		return nil, ErrShape
	}
	p := &Modal4{m: m, k: k, headers: make([]uint32, m*g)}
	// The temporary tag for a long mixed row keeps its value and
	// common count. Recover the exception count from the write cursor.
	n, t := 0, 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for j := range g {
			x := row[j*csrWidth : min(k, (j+1)*csrWidth)]
			v, c, e := modalChoose(x, rule)
			h := modalTag(v, c, e)
			n, t = n+c+e, t+e
			if c > 128 && e > 0 {
				// No final short record uses this temporary high byte.
				h = 0x81000000 | uint32(uint8(v))<<16 | uint32(c-1)
				t++
			}
			p.headers[i*g+j] = h
		}
	}
	p.col = make([]uint16, n)
	p.val = make([]int8, t)
	u, w := 0, 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for j := range g {
			x := row[j*csrWidth : min(k, (j+1)*csrWidth)]
			h := p.headers[i*g+j]
			var v int8
			var c int
			if h >= 0x81000000 {
				v, c = int8(h>>16), int(uint16(h))+1
				p.val[w] = v
				w++
			} else {
				v, c, _ = modalDecode(h)
			}
			first, next := u, u+c
			for l, a := range x {
				if a == 0 {
					continue
				}
				if a == v {
					p.col[first] = uint16(l)
					first++
				} else {
					p.col[next] = uint16(l)
					next++
					p.val[w] = a
					w++
				}
			}
			if h >= 0x81000000 {
				p.headers[i*g+j] = modalPair(c, next-u-c)
			}
			u = next
		}
	}
	return p, nil
}

func (p *Modal4) valid(dst []int32, b []int8) bool {
	return p != nil && p.m > 0 && len(dst) == 4*p.m && len(b) == 4*p.k
}

func (p *Modal4) MulGo4(dst []int32, b []int8, _ []uint32) error {
	if !p.valid(dst, b) {
		return ErrShape
	}
	g := len(p.headers) / p.m
	at, j := 0, 0
	for i := range p.m {
		var sums lanes
		for s := range g {
			h := p.headers[i*g+s]
			v, c, e := modalDecode(h)
			if c > 0 && v == 0 {
				v = p.val[j]
				j++
			}
			y := b[4*s*csrWidth:]
			if c > 0 {
				var group lanes
				for _, idx := range p.col[at : at+c] {
					a := 4 * int(idx)
					for d, t := range y[a : a+4] {
						group[d] += int32(t)
					}
				}
				for d, t := range group {
					sums[d] += int32(v) * t
				}
				at += c
			}
			for _, idx := range p.col[at : at+e] {
				a := 4 * int(idx)
				v := int32(p.val[j])
				for d, t := range y[a : a+4] {
					sums[d] += v * int32(t)
				}
				j++
			}
			at += e
		}
		sums.put(dst, i)
	}
	return nil
}
