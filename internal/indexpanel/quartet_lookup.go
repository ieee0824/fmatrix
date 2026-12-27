//go:build !armprobe

package indexpanel

import "math"

// QuartetLookup is immutable after construction. Its tables are needed
// only to pack new left matrices, never to multiply an encoded matrix.
type QuartetLookup struct {
	entry [10660]uint32
	perm  [70]uint64
	delta [8][32]uint16
	sort  [6][8]uint16
	ready bool
}

// Bytes counts lookup payload; the boolean and struct padding are excluded.
func (q *QuartetLookup) Bytes() int {
	return len(q.entry)*4 + len(q.perm)*8 + len(q.delta)*64 + len(q.sort)*16
}

// P(t,b) counts nondecreasing nonnegative t-tuples summing to <= b.
// P(t,b)-P(t-1,b) is the number whose elements are strictly positive.
func (q *QuartetLookup) distances() {
	var counts [9][29]uint16
	for b := range 29 {
		counts[0][b] = 1
	}
	for t := 1; t <= 8; t++ {
		for b := range 29 {
			counts[t][b] = counts[t-1][b]
			if b >= t {
				q.delta[8-t][b] = counts[t][b-t]
				counts[t][b] += q.delta[8-t][b]
			}
		}
	}
	if int(counts[8][28]) != len(q.entry) {
		panic("profile count")
	}
}

// With the digits sorted, the reverse lexicographic offset telescopes
// to eight independent table lookups after one prefix sum.
func (q *QuartetLookup) index(a [8]uint32) int {
	id, left := 0, 28
	for j, v := range a {
		h := int(v >> 8)
		id += int(q.delta[j][left-(8-j)*h])
		left -= h
	}
	return id
}

// NewQuartetLookup precomputes both the split of each high profile
// and the permutation of the eight low bytes needed by that split.
func NewQuartetLookup() *QuartetLookup {
	q := new(QuartetLookup)
	q.distances()
	stage := 0
	for k := 2; k <= 8; k *= 2 {
		for step := k / 2; step > 0; step /= 2 {
			for i := range 8 {
				if (i&step != 0) != (i&k != 0) {
					q.sort[stage][i] = 0xffff
				}
			}
			stage++
		}
	}
	var e quartetEncoder
	e.init()
	var label [256]byte
	for i, r := range e.order {
		for s := range 2 {
			var mask byte
			var word uint64
			for j := range 4 {
				x, y := r[4*s+j], r[4-4*s+j]
				mask |= 1 << x
				word |= uint64(x)<<(16*j) | uint64(y)<<(16*j+8)
			}
			label[mask] = byte(2*i + s)
			q.perm[2*i+s] = word
		}
	}
	var a [8]uint32
	for rank := 0; ; rank++ {
		var ids [8]uint32
		budget := 28
		for i, h := range a {
			ids[i] = h<<8 | uint32(i)
			budget -= int(h)
		}
		word, tag := e.encode(ids, true)
		var mask byte
		for j := range 4 {
			mask |= 1 << uint8(word>>(16*j))
		}
		which := label[mask]
		id := len(q.entry) - 1 - rank
		if q.perm[which] != word || q.index(ids) != id {
			panic("bad quartet rank")
		}
		q.entry[id] = uint32(tag) | uint32(which)<<16
		i := 7
		for ; i >= 0; i-- {
			budget += int(a[i])
			if int(a[i]+1)*(8-i) <= budget {
				break
			}
		}
		if i < 0 {
			if id != 0 {
				panic("incomplete profiles")
			}
			break
		}
		v := a[i] + 1
		for ; i < 8; i++ {
			a[i] = v
		}
	}
	q.ready = true
	return q
}

func (q *QuartetLookup) scalar(dst *CircleFour, cols []byte) bool {
	if !validColumns(cols, len(dst.low), 128, 16) {
		return false
	}
	for i := range dst.low {
		row := (*[16]byte)(cols[16*i : 16*i+16])
		start := circlePhase(row)
		var a [8]uint32
		for j := range 8 {
			at := start + 2*j
			x, y := int(row[at]), int(row[(at+1)&15])
			id := circleRank(x, (y-x)&127)
			k := j
			for k > 0 && a[k-1] > id {
				a[k] = a[k-1]
				k--
			}
			a[k] = id
		}
		code := q.entry[q.index(a)]
		perm := q.perm[code>>16]
		var low uint64
		for j := range 8 {
			low |= uint64(a[uint8(perm)]&255) << (8 * j)
			perm >>= 8
		}
		dst.low[i], dst.tag[i] = low, uint16(code)
	}
	return true
}

// Pack returns the expanded shared-bit layout. No reference to q is
// retained by the product. The scalar version is a byte-for-byte control.
func (q *QuartetLookup) Pack(cols []byte, m, k, d int, vector bool) (*CircleFour, error) {
	if q == nil || !q.ready || m < 1 || m > math.MaxInt/32 || k != 128 || d != 16 || len(cols) != m*16 {
		return nil, ErrShape
	}
	p := &CircleFour{low: make([]uint64, m), tag: make([]uint16, m), overlap: true}
	p.dictionary(true)
	convert := q.scalar
	if vector {
		convert = q.vector
	}
	if !convert(p, cols) {
		return nil, ErrShape
	}
	return p, nil
}
