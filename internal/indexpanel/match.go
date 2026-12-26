//go:build !armprobe || matchprobe

package indexpanel

import (
	"math/bits"
	"unsafe"
)

// Each bucket has room for the 15 possible quotients of j/9 and a zero.
const buckets = 27

// MatchLayout changes only the right table and its consuming loop.
type MatchLayout uint8

const (
	MatchRows MatchLayout = iota
	MatchColumns
	MatchSingle
)

// Matched stores one 4-bit digit per bucket and a list of unmatched
// entries. Its three layouts have the same encoding of the left matrix.
type Matched struct {
	body   Plan
	key    [buckets][16]byte
	extra  []uint32 // high 24 bits: row, low byte: original column
	layout MatchLayout
}

// The three banks reuse the same quotient as the selector. For each
// fixed quotient the map from the remainder to each bank is injective.
func (p *Matched) dictionaries() (choices [128]uint32) {
	for b := range p.key {
		p.body.panels[b] = panel{width: 15, slots: 1}
		for q := range p.key[b] {
			p.key[b][q] = 255
		}
	}
	for j := range p.body.k {
		q, x := j/9, j%9
		a, h := q%9, q/9
		for _, b := range [3]int{x, 9 + (x+a)%9, 18 + (x+2*a+h)%9} {
			p.key[b][q] = byte(j)
			choices[j] |= 1 << b
		}
	}
	return choices
}

// Each step either finds a free bucket or moves to its current owner.
// prev is a predecessor on the alternating path, with buckets as sentinel.
// Failed searches never modify the current matching.
func augment(owner *[buckets]byte, choices *[128]uint32, used uint32, col byte) uint32 {
	var prev [buckets]byte
	open := choices[col]
	seen := open
	for set := open; set != 0; set &= set - 1 {
		prev[bits.TrailingZeros32(set)] = buckets
	}
	for open != 0 {
		i := bits.TrailingZeros32(open)
		open &= open - 1
		next := choices[owner[i]] &^ seen
		if free := next &^ used; free != 0 {
			j := bits.TrailingZeros32(free)
			used |= 1 << j
			for i != buckets {
				owner[j] = owner[i]
				j, i = i, int(prev[i])
			}
			owner[j] = col
			return used
		}
		seen |= next
		open |= next
		for next != 0 {
			prev[bits.TrailingZeros32(next)] = byte(i)
			next &= next - 1
		}
	}
	return used
}

// PackMatched accepts regular binary rows with up to 16 distinct, sorted
// positions in at most 128 columns. It always builds the requested layout,
// even if the input is too small or has too many spills to save space.
func PackMatched(cols []byte, m, k, d int, layout MatchLayout) (*Matched, error) {
	if m > 1<<24 || k > 128 || d > 16 || layout > MatchSingle || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	p := &Matched{layout: layout, body: Plan{m: m, k: k, maxOnes: d,
		panels: make([]panel, buckets), index: make([]byte, ((m+31)/32)*16*buckets)}}
	choices := p.dictionaries()
	index := p.body.index
	for i := range index {
		index[i] = 0xff
	}
	var owner [buckets]byte
	for i := range m {
		var used uint32
		for _, j := range cols[i*d : (i+1)*d] {
			if free := choices[j] &^ used; free != 0 {
				owner[bits.TrailingZeros32(free)] = j
				used |= free & -free
			} else if more := augment(&owner, &choices, used, j); more != used {
				used = more
			} else {
				p.extra = append(p.extra, uint32(i)<<8|uint32(j))
			}
		}
		base := (i/32)*16*buckets + i%16
		shift := uint(4 * ((i % 32) / 16))
		for used != 0 {
			b := bits.TrailingZeros32(used)
			used &= used - 1
			index[base+16*b] ^= (15 ^ (owner[b] / 9)) << shift
		}
	}
	// Keep exactly the logical exception records, even when append grew
	// a larger backing array. No allocation is needed in Mul4.
	if cap(p.extra) > len(p.extra) {
		saved := make([]uint32, len(p.extra))
		copy(saved, p.extra)
		p.extra = saved
	}
	return p, nil
}

func (p *Matched) Bytes() int    { return p.body.Bytes() + 16*buckets + 4*len(p.extra) }
func (p *Matched) WorkLen4() int { return 16 * buckets }
func (p *Matched) Spills() int   { return len(p.extra) }

// Mul4 rebuilds the dictionary values for this B, overwrites the destination,
// then adds back any exceptions. As with Plan, buffers must be disjoint.
func (p *Matched) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || p.body.m <= 0 || len(dst) != 4*p.body.m || len(b) != 4*p.body.k || len(work) < p.WorkLen4() {
		return ErrShape
	}
	table := unsafe.Slice((*int8)(unsafe.Pointer(&work[0])), 64*buckets)
	for i := range p.key {
		row := table[64*i : 64*(i+1)]
		clear(row)
		if p.layout == MatchRows {
			for q, j := range p.key[i][:15] {
				if j != 255 {
					src := 4 * int(j)
					copy(row[4*q:4*q+4], b[src:src+4])
				}
			}
		} else {
			for q, j := range p.key[i][:15] {
				if j != 255 {
					src := 4 * int(j)
					v := b[src : src+4]
					row[q], row[16+q], row[32+q], row[48+q] = v[0], v[1], v[2], v[3]
				}
			}
		}
	}
	done := 0
	if p.body.m >= 32 {
		if p.layout == MatchRows {
			done = mulBlocks(dst, table, p.body.index, p.body.panels, p.body.m/32, false)
		} else {
			done = p.columnBlocks(dst, table)
		}
	}
	if done < p.body.m {
		if p.layout == MatchRows {
			p.body.scalar(dst, table, done)
		} else {
			p.columnTail(dst, table, done)
		}
	}
	for _, x := range p.extra {
		at, src := 4*int(x>>8), 4*int(x&255)
		for j := range 4 {
			dst[at+j] += int32(b[src+j])
		}
	}
	return nil
}

func (p *Matched) columnTail(dst []int32, table []int8, from int) {
	for i := from; i < p.body.m; i++ {
		at := (i/32)*16*buckets + i%16
		shift := uint(4 * ((i % 32) / 16))
		var sum [4]int32
		for slot := range buckets {
			q := (p.body.index[at+16*slot] >> shift) & 15
			for j := range sum {
				sum[j] += int32(table[64*slot+16*j+int(q)])
			}
		}
		copy(dst[4*i:], sum[:])
	}
}
