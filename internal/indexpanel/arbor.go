//go:build !armprobe || (arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"math/bits"

	"fmatrix/internal/arbor"
)

type ArborMode byte

const (
	ArborTree ArborMode = iota
	ArborPositive
	ArborCenter
	ArborHybrid
	ArborNarrow
	ArborLengths
)

type Arbor struct {
	mode ArborMode
	m, k int
	data []byte
}

// Each bit represents one row. The same planes first hold forced values
// at the tree nodes, then hold additions and subtractions at the edges.
type arborBlock struct {
	plus, minus, parent [255]uint32
	lists               [32][128]byte
}

func (b *arborBlock) encode(src []byte, n, k int, r *arbor.Recipe, out []byte) int {
	live := uint32(1)<<n - 1
	stride := (k + 7) / 8
	first, last := k+r.Trees(), k+r.Count()
	clear(b.plus[:k])
	clear(b.parent[:first])
	for i := range n {
		for j, v := range src[:stride] {
			for ; v != 0; v &= v - 1 {
				b.plus[j*8+bits.TrailingZeros32(uint32(v))] |= 1 << i
			}
		}
		src = src[stride:]
	}
	for j := range k {
		if r.Flipped(j) {
			b.plus[j] ^= live
		}
		b.minus[j] = live ^ b.plus[j]
	}
	for j := k; j < first; j++ {
		x, y := r.Pair(j - k)
		p, q, u, v := b.plus[x], b.minus[x], b.plus[y], b.minus[y]
		b.plus[j] = (p &^ v) | (u &^ q)
		b.minus[j] = (q &^ u) | (v &^ p)
	}
	for j := first - 1; j >= 0; j-- {
		p := b.parent[j]
		value := b.plus[j] | (p &^ b.minus[j])
		if j >= k {
			x, y := r.Pair(j - k)
			b.parent[x], b.parent[y] = value, value
		}
		b.plus[j], b.minus[j] = value&^p, p&^value
	}
	for j := first; j < last; j++ {
		x, y := r.Pair(j - k)
		var p, q uint32
		if x < y {
			p, q = b.plus[x]&b.plus[y], b.minus[x]&b.minus[y]
		} else {
			p, q = b.plus[y]&b.minus[x], b.minus[y]&b.plus[x]
		}
		used := p | q
		b.plus[x] &^= used
		b.minus[x] &^= used
		b.plus[y] &^= used
		b.minus[y] &^= used
		b.plus[j], b.minus[j] = p, q
	}
	var plus, minus [32]int
	for j := range last {
		for t := b.plus[j]; t != 0; t &= t - 1 {
			idx := bits.TrailingZeros32(t)
			b.lists[idx][plus[idx]] = byte(j)
			plus[idx]++
		}
		for t := b.minus[j]; t != 0; t &= t - 1 {
			idx := bits.TrailingZeros32(t)
			b.lists[idx][127-minus[idx]] = byte(j)
			minus[idx]++
		}
	}
	at := 0
	for i := range n {
		x, y := plus[i], minus[i]
		out[at], out[at+1] = byte(x), byte(y)
		at += 2
		at += copy(out[at:], b.lists[i][:x])
		for j := range y {
			out[at] = b.lists[i][127-j]
			at++
		}
	}
	return at
}

// The raw length spelling reserves a second byte for counts above
// either limit. p=128 implies q=0, so (128,255) is an unambiguous escape.
func narrowFirst(p, q byte) (byte, byte, int) {
	if p < 16 && q < 8 {
		return p | q<<4, 0, 1
	}
	if p == 128 {
		return 128, 255, 2
	}
	return p | 128, q, 2
}

func arborData(r *arbor.Recipe, raw []byte, m, k int, mode ArborMode) []byte {
	prefix := 1 + 2*r.Count()
	if mode == ArborCenter {
		prefix += (k + 7) / 8
	}
	size := prefix + len(raw)
	var book [512]byte
	var codes []uint16
	count := 0
	if mode == ArborPositive || mode == ArborCenter {
		size -= m
	}
	if mode == ArborNarrow || mode == ArborLengths {
		if mode == ArborLengths {
			codes = make([]uint16, (k+1)*(k+1))
		}
		for s := raw; len(s) > 0; {
			x, y := s[0], s[1]
			if mode == ArborNarrow {
				if x < 16 && y < 8 {
					size--
				}
			} else {
				j := int(x)*(k+1) + int(y)
				if codes[j] == 0 {
					count++
					if count > 256 {
						break
					}
					book[2*count-2], book[2*count-1] = x, y
					codes[j] = uint16(count)
				}
			}
			s = s[2+int(x)+int(y):]
		}
		if mode == ArborLengths {
			size++
			if count <= 256 {
				size += 2*count - m
			}
		}
	}
	data := make([]byte, size)
	data[0] = r[0]
	at := 1 + copy(data[1:], r[arbor.Header:arbor.Header+2*r.Count()])
	if mode == ArborCenter {
		at += copy(data[at:], r[2:2+(k+7)/8])
	}
	if mode == ArborLengths {
		if count > 256 {
			data[0] |= 128
			copy(data[at+1:], raw)
			return data
		}
		data[at] = byte(count - 1)
		at++
		at += copy(data[at:], book[:2*count])
	}
	if mode == ArborTree || mode == ArborHybrid {
		copy(data[at:], raw)
		return data
	}
	for len(raw) > 0 {
		x, y := raw[0], raw[1]
		n := int(x) + int(y)
		switch mode {
		case ArborPositive, ArborCenter:
			data[at] = x
			at++
		case ArborNarrow:
			a, b, l := narrowFirst(x, y)
			data[at] = a
			if l == 2 {
				data[at+1] = b
			}
			at += l
		case ArborLengths:
			data[at] = byte(codes[int(x)*(k+1)+int(y)] - 1)
			at++
		}
		at += copy(data[at:], raw[2:2+n])
		raw = raw[n+2:]
	}
	return data
}

// PackArbor applies a fixed recipe without using any expected result.
// It owns a compact copy of all metadata required by subsequent products.
func PackArbor(a []int8, m, k int, mode ArborMode, r *arbor.Recipe) (*Arbor, error) {
	if m <= 0 || k < 1 || k > 128 || m > len(a)/k || len(a) != m*k || m > (int(^uint(0)>>1)-1024)/(k+2) ||
		mode > ArborLengths || !r.Valid(k, min(int(mode), arbor.Hybrid)) {
		return nil, ErrShape
	}
	var rows []byte
	if k%8 == 0 {
		var e error
		rows, e = packOctets(a, m, k, false, true)
		if e != nil {
			return nil, e
		}
	} else {
		l, e := PackBinaryLUT(a, m, k, 8)
		if e != nil {
			return nil, e
		}
		rows = l.rows
	}
	buf := make([]byte, m*(k+2))
	var block arborBlock
	n := 0
	for i := 0; i < m; i += 32 {
		n += block.encode(rows[i*((k+7)/8):], min(32, m-i), k, r, buf[n:])
	}
	return &Arbor{mode, m, k, arborData(r, buf[:n], m, k, mode)}, nil
}

func (p *Arbor) Bytes() int { return len(p.data) }
func (p *Arbor) WorkLen4() int {
	entries := p.k + int(p.data[0]&127)
	if p.mode == ArborCenter {
		entries++
	}
	return 2 * entries
}

func (p *Arbor) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	count := int(p.data[0] & 127)
	pairs := p.data[1 : 1+count*2]
	rows := p.data[1+count*2:]
	var flip, book []byte
	mode := p.mode
	if mode == ArborCenter {
		n := (p.k + 7) / 8
		flip, rows = rows[:n], rows[n:]
	}
	if mode == ArborLengths {
		if p.data[0]&128 != 0 {
			mode = ArborHybrid
			rows = rows[1:]
		} else {
			end := 3 + 2*int(rows[0])
			book, rows = rows[1:end], rows[end:]
		}
	}
	if p.nativeArbor(dst, b, w, pairs, flip, book, rows, mode) {
		return nil
	}
	var base uint64
	for j := range p.k {
		x := codeInput(b, j, false)
		if mode == ArborCenter && flip[j/8]&(1<<(j&7)) != 0 {
			base = roundAdd(base, x, false)
			x = altMinus(x)
		}
		putRoundEntry(w, j, x)
	}
	for i := range count {
		x, y := int(pairs[2*i]), int(pairs[2*i+1])
		a, d := roundEntry(w, x), roundEntry(w, y)
		if x > y {
			a = altMinus(a)
		}
		putRoundEntry(w, p.k+i, roundAdd(a, d, false))
	}
	if mode == ArborCenter {
		putRoundEntry(w, p.k+count, base)
	}
	for i := range p.m {
		a, d, n := int(rows[0]), 0, 1
		switch mode {
		case ArborTree, ArborHybrid:
			d, n = int(rows[1]), 2
		case ArborNarrow:
			if a < 128 {
				a, d = a&15, a>>4
			} else {
				a, d, n = a&127, int(rows[1]), 2
				if d == 255 {
					a, d = 128, 0
				}
			}
		case ArborLengths:
			a, d = int(book[2*a]), int(book[2*a+1])
		}
		rows = rows[n:]
		sum := base
		for _, v := range rows[:a] {
			sum = roundAdd(sum, roundEntry(w, int(v)), false)
		}
		for _, v := range rows[a : a+d] {
			sum = roundAdd(sum, altMinus(roundEntry(w, int(v))), false)
		}
		projectStore(dst[4*i:], sum)
		rows = rows[a+d:]
	}
	return nil
}
