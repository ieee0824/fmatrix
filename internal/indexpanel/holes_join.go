//go:build !armprobe || joinprobe

package indexpanel

import "math/bits"

// JoinLayout chooses a decoder for 16-of-22 binary rows. Join8 and
// Join16 read overlapping parts of a 17-bit code as numerical indices.
// JoinCompact has a smaller right table and one dependent byte load.
// Join18 shares numerical entries across two disjoint 9-bit fields.
type JoinLayout uint8

const (
	Join8 JoinLayout = iota + 1
	Join16
	JoinCompact
	Join18
	// JoinExpanded uses exactly PackLookupHoles' codes, materializing
	// the entire second index table up front in the numerical domain.
	JoinExpanded
	// JoinShared places the first 512 entries inside a 2048-entry table.
	JoinShared
)

// JoinedHoles never retains its inverse encoding table.
type JoinedHoles struct {
	h      Holes
	layout JoinLayout
}

// JoinBook is a reusable, read-only inverse for a fixed pair of views.
// The 22 live column numbers and the right side can change. A book is
// only needed during packing. It is safe to drop it before any product.
type JoinBook struct {
	word   [74613]uint32
	lower  [2048]uint32
	upper  [2048]uint16
	layout JoinLayout
}

func (l JoinLayout) recipes() []uint16 {
	switch l {
	case Join8:
		return joined8[:]
	case Join16:
		return joined16[:]
	case JoinCompact:
		return joinedBlocks[:]
	case Join18:
		return joined18[:]
	case JoinShared:
		return joinedShared[:]
	}
	return nil
}

func (l JoinLayout) width() int {
	if l == Join18 {
		return 18
	}
	return 17
}

// pair maps legal codes to physical entries. Negative indices mean
// unused patterns at the boundary of a partially filled table.
func (l JoinLayout) pair(code int) (int, int) {
	switch l {
	case Join8:
		return code >> 8, 512 + (code & 2047)
	case Join16:
		return code >> 7, 1024 + (code & 2047)
	case JoinCompact:
		i := code >> 4 & 1023
		if i >= len(joinedStarts) {
			return -1, -1
		}
		return code & 511, 4*int(joinedStarts[i]) + (code >> 14)
	case Join18:
		return code & 511, 315 + (code >> 9)
	case JoinExpanded:
		return code >> 8, 512 + (code & 8191)
	case JoinShared:
		return code & 511, code >> 6
	}
	return -1, -1
}

// Rank a six-element set by the two halves of its mask. Within a
// fixed lower mask the high masks all have the same cardinality.
// Number just these masks, then offset by the size of all earlier
// blocks. Only two small table reads and an addition remain per row.
func (q *JoinBook) offsets() {
	var count [12]uint16
	for i := range q.upper {
		d := bits.OnesCount(uint(i))
		q.upper[i] = count[d]
		count[d]++
	}
	var start uint32
	for i := range q.lower {
		d := bits.OnesCount(uint(i))
		if d <= 6 {
			q.lower[i] = start
			start += uint32(count[6-d])
		}
	}
	if start != uint32(len(q.word)) {
		panic("22-column rank")
	}
}

func (q *JoinBook) index(mask uint32) uint32 {
	return q.lower[mask&2047] + uint32(q.upper[mask>>11])
}

// NewJoinBook builds a dense inverse only on the 74,613 required
// subsets. Cost is O(2^width), independent of the number of input rows.
// JoinExpanded deliberately uses the original lookup encoder instead.
func NewJoinBook(layout JoinLayout) (*JoinBook, error) {
	keys := layout.recipes()
	if len(keys) == 0 {
		return nil, ErrShape
	}
	q := &JoinBook{layout: layout}
	q.offsets()
	var triples [3072]uint32
	for i, v := range keys {
		if v != 32767 {
			triples[i] = 1<<(v>>10) | 1<<(v>>5&31) | 1<<(v&31)
		}
	}
	// Prefer the lowest legal code. The template certificates and
	// exhaustive tests verify that every requested mask has an entry.
	for code := (1 << layout.width()) - 1; code >= 0; code-- {
		i, j := layout.pair(code)
		if i < 0 || j >= len(keys) {
			continue
		}
		a, b := triples[i], triples[j]
		if a != 0 && b != 0 && a&b == 0 {
			q.word[q.index(a|b)] = uint32(code + 1)
		}
	}
	for i, v := range q.word {
		if v == 0 {
			panic("incomplete joined template")
		}
		q.word[i]--
	}
	return q, nil
}

// Bytes counts the book payload; the recipes belong to the plan.
func (q *JoinBook) Bytes() int {
	return 4*len(q.word) + 4*len(q.lower) + 2*len(q.upper)
}

func (q *JoinBook) Pack(cols []byte, m, k int) (*JoinedHoles, error) {
	if q == nil || len(q.layout.recipes()) == 0 {
		return nil, ErrShape
	}
	live, index, err := activeMap(cols, m, k, 16, 22)
	width := q.layout.width()
	size := projectionBytes(m, width)
	if err != nil || len(live) != 22 || size < 0 {
		return nil, ErrShape
	}
	p := &JoinedHoles{layout: q.layout, h: Holes{m: m, k: k, active: live, data: make([]byte, size), recipes: q.layout.recipes()}}
	for i := range m {
		mask := uint32(1<<22) - 1
		for _, c := range cols[16*i : 16*i+16] {
			mask &^= 1 << index[c]
		}
		start := width * i
		// Widths 17 and 18 end by the third byte, even at the
		// largest reachable starting bit (7 and 6, respectively).
		v := q.word[q.index(mask)] << (start & 7)
		x := (*[3]byte)(p.h.data[start>>3:])
		x[0] |= byte(v)
		x[1], x[2] = byte(v>>8), byte(v>>16)
	}
	return p, nil
}

func PackJoinedHoles(cols []byte, m, k int, layout JoinLayout) (*JoinedHoles, error) {
	if layout == JoinExpanded {
		old, err := PackLookupHoles(cols, m, k)
		if err != nil {
			return nil, err
		}
		p := &JoinedHoles{h: old.h, layout: layout}
		p.h.recipes = make([]uint16, 512+len(lookupSecond))
		copy(p.h.recipes, lookupRecipes[:512])
		for i, j := range lookupSecond {
			p.h.recipes[512+i] = lookupRecipes[j]
		}
		return p, nil
	}
	q, err := NewJoinBook(layout)
	if err != nil {
		return nil, err
	}
	return q.Pack(cols, m, k)
}

func (p *JoinedHoles) row(i int) (int, int) {
	width := p.layout.width()
	pos := width * i
	x := (*[3]byte)(p.h.data[pos>>3:])
	code := (int(x[0]) | int(x[1])<<8 | int(x[2])<<16) >> (pos & 7)
	return p.layout.pair(code & (1<<width - 1))
}

func (p *JoinedHoles) Bytes() int {
	if p.layout == JoinCompact {
		return p.h.Bytes() + len(joinedStarts)
	}
	return p.h.Bytes()
}
func (p *JoinedHoles) WorkLen4() int { return p.h.WorkLen4() }

func (p *JoinedHoles) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.h.m < 1 || len(dst) != 4*p.h.m || len(b) != 4*p.h.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	p.h.laneTable(b, w)
	done := p.scan(dst, w)
	for i := done; i < p.h.m; i++ {
		a, c := p.row(i)
		x, y := roundEntry(w, a), roundEntry(w, c)
		for j := range 4 {
			dst[4*i+j] = (int32(int16(x)) + int32(int16(y))) >> 1
			x >>= 16
			y >>= 16
		}
	}
	return nil
}
