//go:build !armprobe || (quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import "fmatrix/internal/arbor"

// The four-wide methods differ only in the scan. The pair control
// uses the same layout, with a two-byte unit. The tile control changes
// the dictionary but keeps the four-wide Jump scan.
type QuadsMode byte

const (
	QuadsPair QuadsMode = iota
	QuadsPlain
	QuadsHide
	QuadsJump
	QuadsPrime
	QuadsTileJump
)

type Quads struct {
	data     []byte
	m, start int
	mode     QuadsMode
}

// The prefix holds all the information needed to recreate the table.
// Put the complete units at aligned addresses, then the suffixes and
// counts in reverse order. The two cursors meet after the last row,
// including when every row has zero terms.
func quadStream(data []byte, prefix, m int, mode QuadsMode) *Quads {
	unit := 4
	if mode == QuadsPair {
		unit = 2
	}
	start := (prefix + unit - 1) &^ (unit - 1)
	b := make([]byte, len(data)+(start-prefix))
	copy(b, data[:prefix])
	head, tail := start, len(b)
	for s := data[prefix:]; len(s) > 0; {
		n := int(s[0])
		v := s[1 : 1+n]
		s = s[1+n:]
		k := n &^ (unit - 1)
		head += copy(b[head:], v[:k])
		tail--
		b[tail] = byte(n)
		for _, x := range v[k:] {
			tail--
			b[tail] = x
		}
	}
	return &Quads{b, m, start, mode}
}

// PackQuads consumes the same frozen positive recipe as ArborCenter.
// The sampled eight-column variant derives its own dictionary.
func PackQuads(a []int8, m, k int, mode QuadsMode, r *arbor.Recipe) (*Quads, error) {
	if k != 128 || mode > QuadsTileJump {
		return nil, ErrShape
	}
	if mode == QuadsTileJump {
		t, e := PackTiles(a, m, k, TileChoose)
		if e != nil {
			return nil, e
		}
		return quadStream(t.data, tileHeader, m, mode), nil
	}
	p, e := PackArbor(a, m, k, ArborCenter, r)
	if e != nil {
		return nil, e
	}
	return quadStream(p.data, 17+2*int(p.data[0]), m, mode), nil
}

func (p *Quads) Bytes() int { return len(p.data) }
func (p *Quads) WorkLen4() int {
	if p.mode == QuadsTileJump {
		return tileWords
	}
	return 2 * (129 + int(p.data[0]))
}

func (p *Quads) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.quadsNative(dst, b, w) {
		return nil
	}
	p.quadsGo(dst, b, w)
	return nil
}

func (p *Quads) quadsGo(dst []int32, b []int8, w []uint32) {
	var origin uint64
	if p.mode == QuadsTileJump {
		origin = tileTableGo(p.data[:tileHeader], b, w)
	} else {
		pairs := p.data[1 : 1+2*int(p.data[0])]
		flip := p.data[1+len(pairs):]
		for j := range 128 {
			v := codeInput(b, j, false)
			if flip[j/8]>>(j&7)&1 != 0 {
				origin = roundAdd(origin, v, false)
				v = altMinus(v)
			}
			putRoundEntry(w, j, v)
		}
		for j := 0; j < len(pairs); j += 2 {
			x, y := roundEntry(w, int(pairs[j])), roundEntry(w, int(pairs[j+1]))
			putRoundEntry(w, 128+j/2, roundAdd(x, y, false))
		}
		putRoundEntry(w, 128+len(pairs)/2, origin)
	}
	unit := 4
	if p.mode == QuadsPair {
		unit = 2
	}
	head, tail := p.start, len(p.data)
	for i := range p.m {
		tail--
		n := int(p.data[tail])
		end := head + (n &^ (unit - 1))
		acc := origin
		for _, id := range p.data[head:end] {
			acc = roundAdd(acc, roundEntry(w, int(id)), false)
		}
		head = end
		for range n & (unit - 1) {
			tail--
			acc = roundAdd(acc, roundEntry(w, int(p.data[tail])), false)
		}
		projectStore(dst[4*i:], acc)
	}
}
