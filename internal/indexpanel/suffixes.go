//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe)

package indexpanel

import (
	"encoding/binary"
	"slices"

	"fmatrix/internal/coindex"
)

type BitCutMode uint8

const (
	SuffixEdge8 BitCutMode = iota // omit zero bytes, cut at byte boundaries
	SuffixEdge1                   // omit zero bytes, cut at any bit
	SuffixLive                    // omit individual zero columns, cut at any bit
	SuffixLong                    // same columns, choose longest suffixes
)

// BitCutPlan stores one byte per interval per row plus the actual
// bit positions and masks. No row permutation is needed at evaluation.
type BitCutPlan struct {
	m, k int
	data []byte
}

// PackSuffixes accepts a binary matrix with 8..128 columns in multiples of eight.
func PackSuffixes(a []int8, m, k int, mode BitCutMode) (*BitCutPlan, error) {
	if k < 8 || k > 128 || k%8 != 0 || m <= 0 || m > len(a)/k || len(a) != m*k || mode > SuffixLong {
		return nil, ErrShape
	}
	var used [16]byte
	packed := make([]byte, m*(k/8))
	for i := range m {
		for g := range k / 8 {
			var v byte
			for h, x := range a[:8] {
				if uint8(x) > 1 {
					return nil, ErrShape
				}
				v |= byte(x) << h
			}
			a = a[8:]
			packed[g*m+i] = v
			used[g] |= v
		}
	}
	var ids [128]byte
	n := 0
	for j := range k {
		u := used[j/8]
		if u != 0 && (mode < SuffixLive || u>>(j&7)&1 != 0) {
			ids[n] = byte(j)
			n++
		}
	}
	if n == 0 {
		// Preserve a valid one-interval scan even for a zero matrix.
		n = 1
		if mode < SuffixLive {
			n = 8
		}
		for j := range n {
			ids[j] = byte(j)
		}
	}
	step := 1
	if mode == SuffixEdge8 {
		step = 8
	}
	order := ids[:n]
	plan, ok := coindex.PlanSuffixes(packed, m, order, step, mode == SuffixLong)
	if !ok {
		return nil, ErrShape
	}
	return emitSuffixes(packed, m, k, order, plan)
}

// Rebuild only the selected dictionaries. Zero padding never selects
// a term. Check whole masks for equality after probing the hash.
func suffixCodes(packed []byte, m int, ids, keys, codes []byte, ng, off, q int) bool {
	var slots [512]uint16
	count := 0
	size := (len(ids) + 7) / 8
	for i := range m {
		var x [16]byte
		for j, col := range ids {
			bit := (packed[int(col/8)*m+i] >> (col & 7)) & 1
			x[j/8] |= bit << (j & 7)
		}
		key := x[:size]
		h := uint32(2166136261)
		for _, b := range key {
			h = (h ^ uint32(b)) * 16777619
		}
		h = (h * 0x9e3779b1) >> 23
		for {
			v := int(slots[h]) - 1
			if v < 0 {
				if count == q {
					return false
				}
				v = count
				count++
				slots[h] = uint16(count)
				copy(keys[v*size:], key)
			} else if !slices.Equal(keys[v*size:(v+1)*size], key) {
				h = (h + 1) & 511
				continue
			}
			codes[i*ng] = byte(off + v)
			break
		}
	}
	return count == q
}

func emitSuffixes(packed []byte, m, k int, ids []byte, plan coindex.SuffixPlan) (*BitCutPlan, error) {
	ng := plan.Count
	header := stripHeader + 4*ng
	end, peak := header, 0
	var counts [16]int
	for j, p := range plan.Parts[:ng] {
		size := (p.End - p.Start + 7) / 8
		end += (8 + p.Q) * size
		counts[j] = p.Q
		peak = max(peak, size)
	}
	order := stripChoose(counts[:ng], StripWeave)
	data := make([]byte, end+m*ng)
	data[0] = byte((ng - 1) | ((peak - 1) << 4))
	binary.LittleEndian.PutUint16(data[1:], uint16(order.step))
	binary.LittleEndian.PutUint16(data[3:], uint16(order.end))
	at := header
	for j, idx := range order.ids[:ng] {
		p := plan.Parts[idx]
		cols := ids[p.Start:p.End]
		size := (len(cols) + 7) / 8
		pos := stripHeader + 4*j
		data[pos], data[pos+1] = byte(len(cols)), byte(p.Start)
		data[pos+2], data[pos+3] = order.offsets[j], byte(p.Q-1)
		copy(data[at:], cols)
		at += 8 * size
		next := at + size*p.Q
		if !suffixCodes(packed, m, cols, data[at:next], data[end+j:], ng, int(order.offsets[j]), p.Q) {
			return nil, ErrShape
		}
		at = next
	}
	return &BitCutPlan{m, k, data}, nil
}

func (p *BitCutPlan) Groups() int   { return int(p.data[0]&15) + 1 }
func (p *BitCutPlan) MaxWidth() int { return int(p.data[0]>>4) + 1 }
func (p *BitCutPlan) Bytes() int    { return len(p.data) }
func (p *BitCutPlan) WorkLen4() int {
	return 64*p.MaxWidth() + 2*int(binary.LittleEndian.Uint16(p.data[3:]))
}

func (p *BitCutPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeSuffixes(dst, b, w) {
		return nil
	}
	ng, scratch := p.Groups(), 64*p.MaxWidth()
	tmp, table := w[:scratch:scratch], w[scratch:]
	step := int(binary.LittleEndian.Uint16(p.data[1:]))
	at := stripHeader + 4*ng
	for j := range ng {
		pos := stripHeader + 4*j
		size := (int(p.data[pos]) + 7) / 8
		off, q := int(p.data[pos+2]), 1+int(p.data[pos+3])
		for h := range 2 * size {
			var terms [4]uint64
			for d, g := range p.data[at : at+4] {
				terms[d] = codeInput(b, int(g), false)
			}
			at += 4
			roundBlockGo(tmp[h*32:], 0, terms[:], false)
		}
		for v := range q {
			var sum uint64
			for h, x := range p.data[at : at+size] {
				sum = roundAdd(sum, roundEntry(tmp, 32*h+int(x&15)), false)
				sum = roundAdd(sum, roundEntry(tmp, 32*h+16+int(x>>4)), false)
			}
			at += size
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
