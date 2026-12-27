//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe)

package indexpanel

import (
	"encoding/binary"

	"fmatrix/internal/coindex"
)

type TrioMode byte

const (
	TrioFast4 TrioMode = iota
	TrioFast8
	TrioSolo
	TrioPair
	TrioPairOps
	TrioThird
	TrioOps
	TrioSpace
	TrioSafe
)

// A 24-bit key would require a 2 MiB membership bitset. Keep at most
// 256 keys and an index at <= 1/2 load instead. Always compare the
// complete key, and stop counting on the first overflow.
type trioSet struct {
	slot [512]uint16
	key  [256]uint32
}

func (s *trioSet) scan(rows []byte, stride int, g coindex.Part, out []byte, base, step int) int {
	clear(s.slot[:])
	n := 0
	a, b, c := g.ID[0], g.ID[1], g.ID[2]
	for i := 0; len(rows) > 0; i += step {
		k := uint32(rows[a])
		if g.Size >= 2 {
			k |= uint32(rows[b]) << 8
		}
		if g.Size == 3 {
			k |= uint32(rows[c]) << 16
		}
		h := k * 0x9e3779b1 >> 23
		for {
			w := int(s.slot[h]) - 1
			if w < 0 {
				if n == 256 {
					return 257
				}
				s.key[n] = k
				s.slot[h] = uint16(n + 1)
				w = n
				n++
			}
			if s.key[w] == k {
				if out != nil {
					out[i] = byte(base + w)
				}
				break
			}
			h = (h + 1) & 511
		}
		rows = rows[stride:]
	}
	return n
}

func trioLimit(mode TrioMode) int {
	if mode == TrioSolo {
		return 1
	}
	if mode == TrioPair || mode == TrioPairOps {
		return 2
	}
	return 3
}

func (s *trioSet) costs(rows []byte, stride int, mode TrioMode, c *coindex.TripleCosts) {
	for i := range stride {
		part := coindex.Part{ID: [3]uint8{uint8(i)}, Size: 1}
		c.Single[i] = uint16(s.scan(rows, stride, part, nil, 0, 0))
	}
	if trioLimit(mode) == 1 {
		return
	}
	for j := 1; j < stride; j++ {
		for i := range j {
			part := coindex.Part{ID: [3]uint8{uint8(i), uint8(j)}, Size: 2}
			*c.Pair(i, j) = uint16(s.scan(rows, stride, part, nil, 0, 0))
		}
	}
	if trioLimit(mode) == 2 {
		return
	}
	for k := 2; k < stride; k++ {
		for j := 1; j < k; j++ {
			for i := range j {
				p, q, r := int(*c.Pair(i, j)), int(*c.Pair(i, k)), int(*c.Pair(j, k))
				if max(p, q, r) > 256 {
					continue
				}
				// The three two-way cuts are upper bounds, never estimates
				// substituted for the exact cost of an admitted triple.
				if mode == TrioSafe && min(p*int(c.Single[k]), q*int(c.Single[j]), r*int(c.Single[i])) > 256 {
					continue
				}
				part := coindex.Part{ID: [3]uint8{uint8(i), uint8(j), uint8(k)}, Size: 3}
				*c.Triple(i, j, k) = uint16(s.scan(rows, stride, part, nil, 0, 0))
			}
		}
	}
}

type TrioPlan struct {
	m, k int
	full *BinaryLUT
	data []byte
}

func partWords(c *coindex.TripleCosts, g coindex.Part) int {
	a, b, d := int(g.ID[0]), int(g.ID[1]), int(g.ID[2])
	if g.Size == 1 {
		return int(c.Single[a])
	}
	if g.Size == 2 {
		return int(*c.Pair(a, b))
	}
	return int(*c.Triple(a, b, d))
}

// PackTrios accepts one to sixteen whole eight-column input groups.
// Only construction visits the hash table and solves a partition.
// All variants share the same fixed-size code for every output row.
func PackTrios(a []int8, m, k int, mode TrioMode) (*TrioPlan, error) {
	if k%8 != 0 || mode > TrioSafe {
		return nil, ErrShape
	}
	width := 8
	if mode == TrioFast4 {
		width = 4
	}
	src, err := PackBinaryLUT(a, m, k, width)
	if err != nil {
		return nil, err
	}
	if mode == TrioFast4 || mode == TrioFast8 {
		return &TrioPlan{m: m, k: k, full: src}, nil
	}
	stride := k / 8
	var s trioSet
	var c coindex.TripleCosts
	s.costs(src.rows, stride, mode, &c)
	return s.emitTrios(src, mode, &c)
}

// emitTrios is shared by observers with different counting strategies.
// The dictionary and the row codes always follow the original input.
func (s *trioSet) emitTrios(src *BinaryLUT, mode TrioMode, c *coindex.TripleCosts) (*TrioPlan, error) {
	m, k, stride := src.m, src.k, src.k/8
	obj := coindex.Operations
	if mode == TrioSpace {
		obj = coindex.Storage
	}
	if mode == TrioPair || mode == TrioThird {
		obj = coindex.Lookups
	}
	part, ok := coindex.SolveTriples(c, stride, trioLimit(mode), m, obj)
	if !ok {
		return nil, ErrShape
	}
	n := part.Count
	var q [16]int
	header := stripHeader + 4*n
	end, large := header, 0
	for i, g := range part.Parts[:n] {
		q[i] = partWords(c, g)
		end += q[i] * int(g.Size)
		large = max(large, int(g.Size))
	}
	order := stripChoose(q[:n], StripWeave)
	data := make([]byte, end+n*m)
	data[0] = byte(n | large<<5)
	binary.LittleEndian.PutUint16(data[1:], uint16(order.step))
	binary.LittleEndian.PutUint16(data[3:], uint16(order.end))
	at := header
	for i, j := range order.ids[:n] {
		g := part.Parts[j]
		pos := stripHeader + 4*i
		data[pos] = g.ID[0] | g.ID[1]<<4
		data[pos+1] = g.ID[2] | g.Size<<4
		data[pos+2], data[pos+3] = order.offsets[i], byte(q[j]-1)
		if seen := s.scan(src.rows, stride, g, data[end+i:], int(order.offsets[i]), n); seen != q[j] {
			return nil, ErrShape
		}
		for _, key := range s.key[:q[j]] {
			for range g.Size {
				data[at] = byte(key)
				at++
				key >>= 8
			}
		}
	}
	if at != end {
		return nil, ErrShape
	}
	return &TrioPlan{m: m, k: k, data: data}, nil
}

func (p *TrioPlan) Groups() int {
	if p.full != nil {
		return p.k / p.full.width
	}
	return int(p.data[0] & 31)
}
func (p *TrioPlan) Bytes() int {
	if p.full != nil {
		return p.full.Bytes()
	}
	return len(p.data)
}
func (p *TrioPlan) scratch() int { return 64 * int(p.data[0]>>5) }
func (p *TrioPlan) WorkLen4() int {
	if p.full != nil {
		return p.full.WorkLen4()
	}
	return p.scratch() + 2*int(binary.LittleEndian.Uint16(p.data[3:]))
}

func (p *TrioPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != p.m*4 || len(b) != p.k*4 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeTrios(dst, b, w) {
		return nil
	}
	if p.full != nil {
		return p.full.Mul4(dst, b, w)
	}
	ng, size := p.Groups(), p.scratch()
	step := int(binary.LittleEndian.Uint16(p.data[1:]))
	tmp, table := w[:size:size], w[size:]
	at := stripHeader + 4*ng
	for j := range ng {
		pos := stripHeader + 4*j
		ids := int(binary.LittleEndian.Uint16(p.data[pos:]))
		count, off, q := ids>>12, int(p.data[pos+2]), 1+int(p.data[pos+3])
		for h := range 2 * count {
			base := 8*(ids>>(4*(h/2))&15) + 4*(h%2)
			var terms [4]uint64
			for k := range 4 {
				terms[k] = codeInput(b, base+k, false)
			}
			roundBlockGo(tmp[h*32:], 0, terms[:], false)
		}
		for i := range q {
			var v uint64
			for h := range count {
				x := int(p.data[at])
				at++
				v = roundAdd(v, roundEntry(tmp, 32*h+(x&15)), false)
				v = roundAdd(v, roundEntry(tmp, 32*h+16+(x>>4)), false)
			}
			putRoundEntry(table, j*step+off+i, v)
		}
	}
	for i := range p.m {
		var v uint64
		for j, x := range p.data[at : at+ng] {
			v = roundAdd(v, roundEntry(table, j*step+int(x)), false)
		}
		projectStore(dst[4*i:], v)
		at += ng
	}
	return nil
}
