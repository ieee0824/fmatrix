//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"

	"fmatrix/internal/coindex"
)

// WidePlan stores the source set as a 16-bit mask. The number of members
// and their IDs are recovered in increasing order during table creation.
type WidePlan struct {
	m, k int
	data []byte
}

// PackWide accepts a binary matrix, grouped into bytes at the original
// column boundaries. All-zero bytes are excluded before the exact search.
func PackWide(a []int8, m, k, limit int, obj coindex.Objective) (*WidePlan, error) {
	return packWide(a, m, k, limit, obj, false)
}

// PackWideInherited keeps IDs of first children in a 255-byte inverse map.
func PackWideInherited(a []int8, m, k, limit int, obj coindex.Objective) (*WidePlan, error) {
	return packWide(a, m, k, limit, obj, true)
}

func packWide(a []int8, m, k, limit int, obj coindex.Objective, inherit bool) (*WidePlan, error) {
	if k%8 != 0 || limit < 1 || limit > 16 || obj != coindex.Operations && obj != coindex.Storage {
		return nil, ErrShape
	}
	src, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	n, ids := compactActive(src)
	var parts coindex.WidePlan
	var ok bool
	if inherit {
		parts, _, _, ok = coindex.SolveWideSplit(src.rows, n, limit, obj)
	} else {
		parts, _, ok = coindex.SolveWide(src.rows, n, limit, obj)
	}
	if !ok {
		return nil, ErrShape
	}
	return emitWide(src.rows, m, k, ids[:n], parts)
}

func wideIndices(mask uint16, indices *[16]byte) int {
	n := 0
	for mask != 0 {
		indices[n] = byte(bits.TrailingZeros16(mask))
		mask &= mask - 1
		n++
	}
	return n
}

// Emit one byte index per row. Compare all key bytes even on hash
// collisions. The final dictionary doubles as the temporary key array.
func wideCodes(rows []byte, n int, ids []byte, keys, codes []byte, ng, off, q int) bool {
	var slots [512]uint16
	count := 0
	for i := 0; len(rows) > 0; i += ng {
		var h uint32 = 2166136261
		for _, j := range ids {
			h = (h ^ uint32(rows[j])) * 16777619
		}
		h = (h * 0x9e3779b1) >> 23
		for {
			v := int(slots[h]) - 1
			if v < 0 {
				if count >= q {
					return false
				}
				v = count
				count++
				slots[h] = uint16(count)
				for t, j := range ids {
					keys[len(ids)*v+t] = rows[j]
				}
			}
			same := true
			for t, j := range ids {
				if keys[len(ids)*v+t] != rows[j] {
					same = false
					break
				}
			}
			if same {
				codes[i] = byte(off + v)
				break
			}
			h = (h + 1) & 511
		}
		rows = rows[n:]
	}
	return count == q
}

func emitWide(rows []byte, m, k int, active []byte, parts coindex.WidePlan) (*WidePlan, error) {
	ng := parts.Count
	if ng <= 0 || ng > len(active) {
		return nil, ErrShape
	}
	var q [16]int
	var union uint16
	header := stripHeader + 4*ng
	end, maxSize := header, 0
	for i, part := range parts.Parts[:ng] {
		width := bits.OnesCount16(part.Mask)
		if width == 0 || part.Mask&union != 0 || part.Q < 1 || part.Q > 256 {
			return nil, ErrShape
		}
		union |= part.Mask
		q[i] = int(part.Q)
		end += q[i] * width
		maxSize = max(maxSize, width)
	}
	if union != uint16((1<<len(active))-1) {
		return nil, ErrShape
	}
	order := stripChoose(q[:ng], StripWeave)
	data := make([]byte, end+m*ng)
	data[0] = byte((ng - 1) | ((maxSize - 1) << 4))
	binary.LittleEndian.PutUint16(data[1:], uint16(order.step))
	binary.LittleEndian.PutUint16(data[3:], uint16(order.end))
	at := header
	for t, j := range order.ids[:ng] {
		var ids [16]byte
		width := wideIndices(parts.Parts[j].Mask, &ids)
		var original uint16
		for _, g := range ids[:width] {
			original |= 1 << active[g]
		}
		pos := stripHeader + 4*t
		binary.LittleEndian.PutUint16(data[pos:], original)
		data[pos+2], data[pos+3] = order.offsets[t], byte(q[j]-1)
		next := at + width*q[j]
		if !wideCodes(rows, len(active), ids[:width], data[at:next], data[end+t:], ng, int(order.offsets[t]), q[j]) {
			return nil, ErrShape
		}
		at = next
	}
	return &WidePlan{m, k, data}, nil
}

func (p *WidePlan) Groups() int   { return 1 + int(p.data[0]&15) }
func (p *WidePlan) MaxWidth() int { return 1 + int(p.data[0]>>4) }
func (p *WidePlan) Bytes() int    { return len(p.data) }
func (p *WidePlan) WorkLen4() int {
	return 64*p.MaxWidth() + 2*int(binary.LittleEndian.Uint16(p.data[3:]))
}

func (p *WidePlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeWide(dst, b, w) {
		return nil
	}
	ng, scratch := p.Groups(), 64*p.MaxWidth()
	tmp, table := w[:scratch:scratch], w[scratch:]
	step := int(binary.LittleEndian.Uint16(p.data[1:]))
	at := stripHeader + 4*ng
	for j := range ng {
		pos := stripHeader + 4*j
		var ids [16]byte
		width := wideIndices(binary.LittleEndian.Uint16(p.data[pos:]), &ids)
		off, q := int(p.data[pos+2]), 1+int(p.data[pos+3])
		for h := range 2 * width {
			base := 8*int(ids[h/2]) + 4*(h%2)
			var terms [4]uint64
			for d := range 4 {
				terms[d] = codeInput(b, base+d, false)
			}
			roundBlockGo(tmp[h*32:], 0, terms[:], false)
		}
		for v := range q {
			var sum uint64
			for h := range width {
				x := int(p.data[at])
				at++
				sum = roundAdd(sum, roundEntry(tmp, 32*h+(x&15)), false)
				sum = roundAdd(sum, roundEntry(tmp, 32*h+16+(x>>4)), false)
			}
			putRoundEntry(table, step*j+off+v, sum)
		}
	}
	for i := range p.m {
		var sum uint64
		for j, x := range p.data[at : at+ng] {
			sum = roundAdd(sum, roundEntry(table, step*j+int(x)), false)
		}
		projectStore(dst[4*i:], sum)
		at += ng
	}
	return nil
}
