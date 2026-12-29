//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// Rows use four independent 32-bit words so no wide variable shifts
// or multiply-by-128 row indexing are required during refinement.
type peelMask [4]uint32

func (x peelMask) bit(j int) uint32 { return (x[j>>5] >> (j & 31)) & 1 }

func (x *peelMask) set(j int) { x[j>>5] |= 1 << (j & 31) }

func (x peelMask) width() int {
	return bits.OnesCount32(x[0]) + bits.OnesCount32(x[1]) + bits.OnesCount32(x[2]) + bits.OnesCount32(x[3])
}

func peelRows(a []int8, m, k int) ([]peelMask, peelMask, error) {
	var active peelMask
	if k < 8 || k > 128 || k%8 != 0 || m <= 0 || m > 65536 || len(a) != m*k {
		return nil, active, ErrShape
	}
	rows := make([]peelMask, m)
	for i := range rows {
		for g := range k / 8 {
			var v uint32
			for h, x := range a[:8] {
				if uint8(x) > 1 {
					return nil, peelMask{}, ErrShape
				}
				v |= uint32(x) << h
			}
			a = a[8:]
			v <<= (g & 3) * 8
			rows[i][g>>2] |= v
			active[g>>2] |= v
		}
	}
	return rows, active, nil
}

type peelTable struct {
	terms []peelMask
	code  []byte
}

// Refine a partition by a single bit. At the 257th child undo the
// writes already performed. Every valid parent/child ID fits a byte,
// but zero is reserved for an unseen entry in the 512-entry map.
func peelRefine(rows []peelMask, code []byte, j int) int {
	var ids [512]uint16
	var parent [256]byte
	n := 0
	word, shift := j>>5, j&31
	for i := range rows {
		prev := code[i]
		key := 2*int(prev) + int((rows[i][word]>>shift)&1)
		v := ids[key]
		if v == 0 {
			if n == 256 {
				for h, v := range code[:i] {
					code[h] = parent[v]
				}
				return 0
			}
			parent[n] = prev
			n++
			v = uint16(n)
			ids[key] = v
		}
		code[i] = byte(v - 1)
	}
	return n
}

// Prefix features partition the rows. Each table can also include
// any feature that is one throughout its class. Removing such a feature
// from EVERY class would in general lose information.
func peelTake(rows []peelMask, active peelMask, k, start int, extend bool) (peelTable, peelMask) {
	code := make([]byte, len(rows))
	var core peelMask
	q := 1
	for d := range k {
		j := start + d
		if j >= k {
			j -= k
		}
		if active.bit(j) == 0 {
			continue
		}
		size := peelRefine(rows, code, j)
		if size == 0 {
			break
		}
		q = size
		core.set(j)
		// Even if subsequent columns do not split any class, their
		// one bits will be included by the full intersection below.
		if q == 256 && extend {
			break
		}
	}
	terms := make([]peelMask, q)
	limit := core
	if extend {
		limit = active
	}
	for i := range terms {
		terms[i] = limit
	}
	for i, x := range rows {
		v := &terms[code[i]]
		v[0] &= x[0]
		v[1] &= x[1]
		v[2] &= x[2]
		v[3] &= x[3]
	}
	var next peelMask
	for i, r := range rows {
		v := &terms[code[i]]
		for h := range r {
			a := r[h] ^ v[h] // subset of r, so this is integer subtraction
			rows[i][h] = a
			next[h] |= a
		}
	}
	return peelTable{terms, code}, next
}

// PackPeel factors binary rows into a sum of table entries. An original
// column may appear in many tables but in at most one entry per row.
// With extend=false only the actual prefix is removed at every step.
func PackPeel(a []int8, m, k, start int, extend bool) (*BitCutPlan, error) {
	if start < 0 || start >= k {
		return nil, ErrShape
	}
	var groups [16]peelTable
	n, err := peelGroups(a, m, k, start, extend, &groups)
	if err != nil {
		return nil, err
	}
	return emitPeel(groups[:n], m, k)
}

func peelGroups(a []int8, m, k, start int, extend bool, groups *[16]peelTable) (int, error) {
	rows, active, err := peelRows(a, m, k)
	if err != nil {
		return 0, err
	}
	for j := range k / 8 {
		groups[j], active = peelTake(rows, active, k, start, extend)
		if active == (peelMask{}) {
			return j + 1, nil
		}
	}
	return 0, ErrShape
}

// Reuse the BitCutPlan layout, including the same strip placement, table
// maker and ARM row scan. Empty supports get one zero-padded column.
func emitPeel(groups []peelTable, m, k int) (*BitCutPlan, error) {
	ng := len(groups)
	header := stripHeader + 4*ng
	end, peak := header, 0
	var counts [16]int
	var used [16]peelMask
	for g, p := range groups {
		if len(p.terms) < 1 || len(p.terms) > 256 || len(p.code) != m {
			return nil, ErrShape
		}
		counts[g] = len(p.terms)
		for _, x := range p.terms {
			for h := range x {
				used[g][h] |= x[h]
			}
		}
		if used[g] == (peelMask{}) {
			used[g].set(0)
		}
		size := (used[g].width() + 7) / 8
		peak = max(peak, size)
		end += (8 + counts[g]) * size
	}
	order := stripChoose(counts[:ng], StripWeave)
	data := make([]byte, end+m*ng)
	data[0] = byte(ng-1) | byte(peak-1)<<4
	binary.LittleEndian.PutUint16(data[1:], uint16(order.step))
	binary.LittleEndian.PutUint16(data[3:], uint16(order.end))
	at := header
	for j, g := range order.ids[:ng] {
		p, off := groups[g], order.offsets[j]
		width := 0
		for col := range k {
			if used[g].bit(col) != 0 {
				data[at+width] = byte(col)
				width++
			}
		}
		if width != used[g].width() {
			return nil, ErrShape
		}
		size := (width + 7) / 8
		pos := stripHeader + 4*j
		data[pos], data[pos+1] = byte(width), byte(g)
		data[pos+2], data[pos+3] = off, byte(counts[g]-1)
		ids := data[at : at+width]
		at += size * 8
		for _, x := range p.terms {
			for d, col := range ids {
				data[at+d/8] |= byte(x.bit(int(col))) << (d & 7)
			}
			at += size
		}
		for i, v := range p.code {
			if int(v) >= counts[g] {
				return nil, ErrShape
			}
			data[end+i*ng+j] = off + v
		}
	}
	return &BitCutPlan{m, k, data}, nil
}
