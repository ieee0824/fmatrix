package orbit

import (
	"math/bits"
	"slices"
)

const (
	twinDiagonal = iota
	twinFull
	twinAligned
	twinPerRow
	twinSparse
)

func (p *TwinPacked) positionBytes() int {
	switch p.positions {
	case twinPerRow:
		return int(p.count) * twinByteWidth(p.n)
	case twinSparse:
		_, n := twinMonoSize(p.m<<bits.Len(uint(p.n-1)), int(p.count))
		return n
	}
	return 0
}

func twinTermOrder(x, y twinTerm) int {
	if x.row != y.row {
		return int(x.row - y.row)
	}
	return int(x.col - y.col)
}

// The public constructors produce distinct nonzero positions. Sort
// a private copy only if required. The original plan remains usable.
func (p *TwinPacked) encodePositions(t []twinTerm, rows, cols []byte) ([]twinTerm, []byte) {
	if !slices.IsSortedFunc(t, twinTermOrder) {
		t = slices.Clone(t)
		slices.SortFunc(t, twinTermOrder)
	}
	row, diag := true, true
	for i, e := range t {
		row = row && int(e.row) == i
		diag = diag && e.row == e.col
	}
	switch {
	case row && diag:
		p.positions = twinDiagonal
		return t, nil
	case len(t) == p.m*p.n:
		p.positions = twinFull
		return t, nil
	case row:
		// A matching by path rank needs no third permutation.
		if len(t) == p.m && p.n == p.m &&
			int(p.row.edges) == p.m-1 && int(p.col.edges) == p.n-1 &&
			p.rowMode&twinAxisKind >= twinChain && p.colMode&twinAxisKind >= twinChain {
			i := 0
			for ; i < p.m; i++ {
				r := twinChainID(rows, p.m, p.rowMode, i)
				c := twinChainID(cols, p.n, p.colMode, i)
				if int(t[r].col) != c {
					break
				}
			}
			if i == p.m {
				p.positions = twinAligned
				ordered := make([]twinTerm, len(t))
				for i := range ordered {
					ordered[i] = t[twinChainID(rows, p.m, p.rowMode, i)]
				}
				return ordered, nil
			}
		}
		p.positions = twinPerRow
		w := twinByteWidth(p.n)
		out := make([]byte, len(t)*w)
		for i, e := range t {
			twinPut(out[i*w:], w, uint64(e.col))
		}
		return t, out
	}
	p.positions = twinSparse
	z := bits.Len(uint(p.n - 1))
	out := make([]byte, p.positionBytes())
	seq := twinMonotone(out, p.m<<z, len(t))
	for i, e := range t {
		seq.put(i, int(e.row)<<z|int(e.col))
	}
	return t, out
}

// The low nibble is a signed integer width. Constant +1 and -1 take
// no payload. A binary alphabet +/-c costs a base and one sign bit
// per entry. In the mixed mode use two bits for 0=stored, 1=+1, 2=-1.
const (
	twinWordsMode = iota << 4
	twinSame
	twinMinusOne
	twinOpposite
	twinTagged
)

func twinPackValues(t []twinTerm) (uint8, []byte) {
	if len(t) == 0 {
		return 0, nil
	}
	c := t[0].value
	same, opposite, w, other := true, true, 1, 0
	for _, e := range t {
		v := e.value
		same = same && v == c
		opposite = opposite && (v == c || v == -c)
		if v != 1 && v != -1 {
			w = max(w, valueWidth(v))
			other++
		}
	}
	if same {
		if c == 1 {
			return twinSame, nil
		}
		if c == -1 {
			return twinMinusOne, nil
		}
		out := make([]byte, w)
		twinPut(out, w, uint64(c))
		return twinSame | uint8(w), out
	}
	if opposite {
		if other == 0 {
			c, w = 1, 0
		} else {
			if valueWidth(-c) < valueWidth(c) {
				c = -c
			}
			w = valueWidth(c)
		}
		out := make([]byte, w+twinBitBytes(len(t)))
		twinPut(out, w, uint64(c))
		for i, e := range t {
			if e.value != c {
				twinMark(out[w:], i)
			}
		}
		return twinOpposite | uint8(w), out
	}

	tags := (len(t) + 3) / 4
	if tags+other*w < len(t)*w {
		out := make([]byte, tags+other*w)
		at := tags
		for i, e := range t {
			switch e.value {
			case 1:
				out[i>>2] |= 1 << (2 * (i & 3))
			case -1:
				out[i>>2] |= 2 << (2 * (i & 3))
			default:
				twinPut(out[at:], w, uint64(e.value))
				at += w
			}
		}
		return twinTagged | uint8(w), out
	}
	out := make([]byte, len(t)*w)
	for i, e := range t {
		twinPut(out[i*w:], w, uint64(e.value))
	}
	return twinWordsMode | uint8(w), out
}

type twinValueScan struct {
	kind   uint8
	size   int
	common int64
	b, tag []byte
}

func twinOpenValues(b []byte, mode uint8, count int) twinValueScan {
	x := twinValueScan{kind: mode & 240, size: int(mode & 15), b: b}
	switch x.kind {
	case twinSame, twinOpposite:
		x.common = 1
		if x.size > 0 {
			x.common = twinSignedWord(b, x.size)
		}
		x.tag = b[x.size:]
	case twinMinusOne:
		x.common = -1
	case twinTagged:
		h := (count + 3) / 4
		x.tag, x.b = b[:h], b[h:]
	}
	return x
}

func (x *twinValueScan) get(i int) int64 {
	switch x.kind {
	case twinSame, twinMinusOne:
		return x.common
	case twinOpposite:
		if twinMarked(x.tag, i) {
			return -x.common
		}
		return x.common
	case twinTagged:
		switch (x.tag[i>>2] >> (2 * (i & 3))) & 3 {
		case 1:
			return 1
		case 2:
			return -1
		}
	}
	v := twinSignedWord(x.b, x.size)
	x.b = x.b[x.size:]
	return v
}

func (p *TwinPacked) applyTerms(y, x []int64, width int, rows, cols, b []byte) {
	t := int(p.count)
	stop := p.positionBytes()
	values := twinOpenValues(b[stop:], p.values, t)
	w := twinByteWidth(p.n)
	z := bits.Len(uint(p.n - 1))
	var seq twinMono
	if p.positions == twinSparse {
		seq = twinMonotone(b[:stop], p.m<<z, t)
	}
	r, c := 0, -1
	for i := range t {
		switch p.positions {
		case twinFull:
			c++
			if c == p.n {
				r, c = r+1, 0
			}
		case twinDiagonal:
			r, c = i, i
		case twinAligned:
			r = twinChainID(rows, p.m, p.rowMode, i)
			c = twinChainID(cols, p.n, p.colMode, i)
		case twinPerRow:
			r, c = i, int(twinGet(b[i*w:], w))
		case twinSparse:
			id := seq.get(i)
			r, c = id>>z, id&((1<<z)-1)
		}
		a := values.get(i)
		if width == 1 {
			y[r] += a * x[c]
		} else {
			dst, src := y[r*width:][:width], x[c*width:][:width]
			for j, v := range src {
				dst[j] += a * v
			}
		}
	}
}
