package lowbit

import (
	"errors"
	"slices"
)

// ErrIndexBits indicates a code outside 1..7 bits. Zero selects a size
// automatically and also considers retaining the packed bytes verbatim.
var ErrIndexBits = errors.New("lowbit: choose 1..7 index bits or zero for automatic selection")

// IndexedLeft indexes frequent packed bytes. Uncommon bytes are kept
// verbatim in a parallel literal stream. All integer digits remain exact.
type IndexedLeft struct {
	layout  Left
	bits    int
	table   []int8
	code    []byte
	literal []int8
	order   []uint8
	local   bool
	// Only benchmark controls request the earlier literal scan.
	originalScan bool
}

// The padding allows a 16-byte read even after the last exception.
// It is absent in the direct (no literals) format.
const literalGuard = 16

type byteCounts [256]int

func (count *byteCounts) order() []int8 {
	return count.ordered(make([]int8, 0, len(count)))
}

func (count *byteCounts) ordered(v []int8) []int8 {
	for i, n := range count {
		if n > 0 {
			v = append(v, int8(i))
		}
	}
	slices.SortFunc(v, func(a, b int8) int {
		if d := count[uint8(b)] - count[uint8(a)]; d != 0 {
			return d
		}
		return int(uint8(a)) - int(uint8(b))
	})
	return v
}

type indexPlan struct{ bits, direct, literals int }

func (p indexPlan) bytes(size int) int64 {
	if p.bits == 8 {
		return int64(size)
	}
	c := int64(size/8)*int64(p.bits) + int64(1<<p.bits)
	if p.literals > 0 {
		c += int64(p.literals) + literalGuard
	}
	return c
}

// With at least one exception, index zero has to be reserved. For a
// fixed width, selecting the most frequent remaining symbols maximizes
// the number of bytes that are covered by the direct table.
func (cnt *byteCounts) choose(size int, order []int8, bits int) indexPlan {
	best := indexPlan{bits: 8}
	for b := 1; b <= 7; b++ {
		if bits != 0 && bits != b {
			continue
		}
		q := indexPlan{bits: b, direct: len(order)}
		if q.direct > 1<<b {
			q.direct = (1 << b) - 1
			q.literals = size
			for _, x := range order[:q.direct] {
				q.literals -= cnt[uint8(x)]
			}
		}
		if bits == b || q.bytes(size) < best.bytes(size) {
			best = q
		}
	}
	return best
}

// Index builds a lossless byte dictionary for the packed digit stream.
// With bits=0 it chooses the smallest resident representation, including
// direct storage on ties. Scratch and conversion time are separate costs.
// Explicit widths 1..7 force that format even if it increases the size.
func (l *Left) Index(bits int) (*IndexedLeft, error) {
	if l.m == 0 {
		return nil, ErrShape
	}
	if bits < 0 || bits > 7 {
		return nil, ErrIndexBits
	}
	var cnt byteCounts
	for _, x := range l.data {
		cnt[uint8(x)]++
	}
	order := cnt.order()
	plan := cnt.choose(len(l.data), order, bits)
	return l.buildIndex(plan, order, nil), nil
}

func (l *Left) buildIndex(plan indexPlan, order []int8, perm []uint8) *IndexedLeft {
	p := &IndexedLeft{layout: *l, bits: plan.bits}
	if p.bits == 8 {
		return p
	}
	p.layout.data = nil
	p.table = make([]int8, 1<<p.bits)
	p.code = make([]byte, len(l.data)/8*p.bits)
	var inverse [256]byte
	start := 0
	if plan.literals > 0 {
		p.literal = make([]int8, plan.literals+literalGuard)
		start = 1
	}
	for i, x := range order[:plan.direct] {
		p.table[start+i] = x
		inverse[uint8(x)] = byte(start + i)
	}
	pos := 0
	encode := func(offset int, src []int8) {
		if start != 0 {
			for _, x := range src {
				if inverse[uint8(x)] == 0 {
					p.literal[pos] = x
					pos++
				}
			}
		}
		packIndex(p.code[offset/8*p.bits:], src, &inverse, p.bits)
	}
	if perm == nil {
		encode(0, l.data)
	} else {
		p.order = make([]uint8, 8)
		copy(p.order, perm)
		p.layout.sum = make([]int32, l.m)
		copy(p.layout.sum, l.sum)
		for i := 0; i+8 <= l.m; i += 8 {
			for j, r := range perm {
				p.layout.sum[i+j] = l.sum[i+int(r)]
			}
		}
		l.permutePacked(perm, encode)
	}
	return p
}

// In a complete block, lane i stores the codes of bytes i, i+16,
// ..., i+112. All sixteen lanes carry the same bit shifts. A partial
// block has fewer lanes and is found only at the very end.
func packIndex(code []byte, src []int8, inverse *[256]byte, bits int) {
	for len(src) > 0 {
		lanes := min(16, len(src)/8)
		for j := range lanes {
			var u uint64
			for i := range 8 {
				u |= uint64(inverse[uint8(src[i*lanes+j])]) << uint(i*bits)
			}
			for i := range bits {
				code[i*lanes+j] = byte(u >> uint(8*i))
			}
		}
		src = src[lanes*8:]
		code = code[lanes*bits:]
	}
}

// Dims returns m, k and the original signed digit width.
func (p *IndexedLeft) Dims() (int, int, int) { return p.layout.Dims() }

// Encoding returns the number of bits per index and the total number
// of verbatim entries, counting a reused local entry only once.
// A width of eight means direct packed bytes.
func (p *IndexedLeft) Encoding() (int, int) { return p.bits, max(0, len(p.literal)-literalGuard) }

// Bytes counts all input buffers, including the translation table,
// guard bytes, padded lanes and row sums. It excludes Go headers.
func (p *IndexedLeft) Bytes() int64 {
	return p.layout.Bytes() + int64(len(p.table)) + int64(len(p.code)) + int64(len(p.literal)) + int64(len(p.order))
}

func (p *IndexedLeft) packedSize() int {
	l := &p.layout
	return (l.m + 7) / 8 * l.pitch * l.width
}

// WorkBytes is the shortest whole number of strips that ends at a code
// block boundary, or the whole packed matrix when smaller. Direct storage
// does not need any work memory.
func (p *IndexedLeft) WorkBytes() int {
	if p.bits == 8 || p.bits == 0 {
		return 0
	}
	full := p.packedSize()
	unit := p.layout.pitch * p.layout.width
	for unit%128 != 0 {
		if unit > full/2 {
			return full
		}
		unit *= 2
	}
	return unit
}
