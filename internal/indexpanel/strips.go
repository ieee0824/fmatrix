//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// StripMode chooses a layout for independently numbered subset tables.
// Only the byte offsets read by the uniform row loop are stored per row.
type StripMode uint8

const (
	StripRoom  StripMode = iota // allocate a full 256 words per group
	StripPeak                   // disjoint tables, same pitch as the longest
	StripTight                  // earliest available positions in overlapping windows
	StripWeave                  // also try interleaving large and small tables
	StripPair                   // try eight pairs of adjacent bytes, else Tight
)

type StripPlan struct {
	m    int
	data []byte // groups, step, end, triples, sorted masks, row stream
}

type stripOrder struct {
	ids       [16]int
	offsets   [16]byte
	step, end int
}

// The union of windows i..j has at most limit+(j-i)*step slots.
// The same bound suffices by placing groups in earliest possible slots.
func stripStep(q []int, limit int) int {
	p := 0
	for i := range q {
		size := q[i]
		for j := i + 1; j < len(q); j++ {
			size += q[j]
			if size > limit {
				p = max(p, (size-limit-1)/(j-i)+1)
			}
		}
	}
	return p
}

func stripPlace(q []int, ids [16]int, mode StripMode) stripOrder {
	v := stripOrder{ids: ids}
	var sizes [16]int
	for j, g := range ids[:len(q)] {
		sizes[j] = q[g]
		v.step = max(v.step, q[g])
	}
	if mode == StripRoom {
		v.step = 256
	} else if mode != StripPeak {
		v.step = stripStep(sizes[:len(q)], 256)
	}
	for j, g := range ids[:len(q)] {
		base := j * v.step
		pos := max(base, v.end)
		v.offsets[j] = byte(pos - base)
		v.end = pos + q[g]
	}
	if mode == StripRoom {
		v.end = 256 * len(q)
	}
	return v
}

func stripChoose(q []int, mode StripMode) stripOrder {
	var ids [16]int
	for i := range q {
		ids[i] = i
	}
	best := stripPlace(q, ids, mode)
	if mode != StripWeave {
		return best
	}
	for i := 1; i < len(q); i++ {
		for j := i; j > 0 && q[ids[j-1]] > q[ids[j]]; j-- {
			ids[j], ids[j-1] = ids[j-1], ids[j]
		}
	}
	for first := range 2 {
		var order [16]int
		for i := range q {
			j := i / 2
			if i&1 == first {
				j = len(q) - 1 - j
			}
			order[i] = ids[j]
		}
		v := stripPlace(q, order, mode)
		if v.end < best.end || (v.end == best.end && v.step < best.step) {
			best = v
		}
	}
	return best
}

type stripCodes struct {
	counts [16]int
	masks  [16][256]uint16
}

// Assign dense ranks in numeric order, with no hash collisions and without
// a 65,536-entry integer dictionary. For the byte case src and dst alias.
// A failing pair trial only writes to its own, separate rank stream.
func (d *stripCodes) rank(src, dst []byte, m, groups int) bool {
	var seen [1024]uint64
	var start [1024]uint16
	size := 16 / groups
	words := 1 << (size*8 - 6)
	for g := range groups {
		clear(seen[:words])
		n := 0
		for i := range m {
			j := 16*i + g*size
			key := int(src[j])
			if size == 2 {
				key |= int(src[j+1]) << 8
			}
			bit := uint64(1) << (key & 63)
			if seen[key>>6]&bit == 0 {
				n++
				if n > 256 {
					return false
				}
				seen[key>>6] |= bit
			}
		}
		d.counts[g] = n
		r := 0
		for block, x := range seen[:words] {
			start[block] = uint16(r)
			for x != 0 {
				d.masks[g][r] = uint16(64*block + bits.TrailingZeros64(x))
				r++
				x &= x - 1
			}
		}
		for i := range m {
			j := 16*i + g*size
			key := int(src[j])
			if size == 2 {
				key |= int(src[j+1]) << 8
			}
			lower := (uint64(1) << (key & 63)) - 1
			dst[groups*i+g] = byte(int(start[key>>6]) + bits.OnesCount64(seen[key>>6]&lower))
		}
	}
	return true
}

const stripHeader = 5

// PackStrips accepts every binary 128-column left matrix. Row order is
// preserved even if the order of the tables changes.
func PackStrips(a []int8, m, k int, mode StripMode) (*StripPlan, error) {
	if k != 128 || mode > StripPair {
		return nil, ErrShape
	}
	src, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	var d stripCodes
	groups, ranks := 16, src.rows
	if mode == StripPair {
		dst := make([]byte, 8*m)
		if d.rank(src.rows, dst, m, 8) {
			groups, ranks = 8, dst
		}
		mode = StripTight
	}
	if groups == 16 && !d.rank(src.rows, ranks, m, 16) {
		return nil, ErrShape
	}
	v := stripChoose(d.counts[:groups], mode)
	num := stripHeader + 3*groups
	for _, q := range d.counts[:groups] {
		num += q * (16 / groups)
	}
	data := make([]byte, num+m*groups)
	data[0] = byte(groups)
	binary.LittleEndian.PutUint16(data[1:], uint16(v.step))
	binary.LittleEndian.PutUint16(data[3:], uint16(v.end))
	at := stripHeader + 3*groups
	for j, g := range v.ids[:groups] {
		pos := stripHeader + 3*j
		data[pos], data[pos+1], data[pos+2] = byte(g), v.offsets[j], byte(d.counts[g]-1)
		for _, mask := range d.masks[g][:d.counts[g]] {
			data[at] = byte(mask)
			at++
			if groups == 8 {
				data[at] = byte(mask >> 8)
				at++
			}
		}
		for i := range m {
			data[num+groups*i+j] = v.offsets[j] + ranks[groups*i+g]
		}
	}
	return &StripPlan{m, data}, nil
}

func (p *StripPlan) Groups() int { return int(p.data[0]) }
func (p *StripPlan) Pitch() int  { return int(binary.LittleEndian.Uint16(p.data[1:])) }
func (p *StripPlan) Bytes() int  { return len(p.data) }
func (p *StripPlan) WorkLen4() int {
	return 2 * (int(binary.LittleEndian.Uint16(p.data[3:])) + 512/p.Groups())
}

// Include the 32 or 64 temporary nibble sums in the caller's workspace.
// On each invocation every referenced word is generated exactly once.
func (p *StripPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != p.m*4 || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	groups, step := p.Groups(), p.Pitch()
	s := 1024 / groups
	tmp, w := w[:s:s], w[s:]
	at := stripHeader + 3*groups
	for j := range groups {
		pos := stripHeader + 3*j
		g, off, n := int(p.data[pos]), int(p.data[pos+1]), int(p.data[pos+2])+1
		for k := range 32 / groups {
			var terms [4]uint64
			for h := range 4 {
				terms[h] = codeInput(b, g*(128/groups)+4*k+h, false)
			}
			roundBlockGo(tmp[32*k:], 0, terms[:], false)
		}
		base := j*step + off
		for i := range n {
			key := p.data[at]
			at++
			sum := roundAdd(roundEntry(tmp, int(key&15)), roundEntry(tmp, 16+int(key>>4)), false)
			if groups == 8 {
				key = p.data[at]
				at++
				sum = roundAdd(sum, roundEntry(tmp, 32+int(key&15)), false)
				sum = roundAdd(sum, roundEntry(tmp, 48+int(key>>4)), false)
			}
			putRoundEntry(w, base+i, sum)
		}
	}
	rows := p.data[at:]
	if groups == 16 && pitchNative(dst, w, rows, 8*step) || groups == 8 && stripEightNative(dst, w, rows, 8*step) {
		return nil
	}
	for i := range p.m {
		var sum uint64
		for j, key := range rows[groups*i : groups*i+groups] {
			sum = roundAdd(sum, roundEntry(w, j*step+int(key)), false)
		}
		projectStore(dst[4*i:], sum)
	}
	return nil
}
