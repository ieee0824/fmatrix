//go:build !armprobe || (alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// AlternatingMode changes which terms a row may use and how their signs
// are encoded. Column numbers are zero based, P_j is the sum before j.
type AlternatingMode uint8

const (
	AltIndex    AlternatingMode = iota // raw columns, direct RHS access
	AltSingle                          // the same columns in a widened table
	AltRuns                            // one or two endpoints, including singletons
	AltSplit                           // two counts, add then subtract
	AltSeparate                        // two codebooks, duplicate raw entries
	AltShared                          // overlap the raw entries of both books
)

type Alternating struct {
	m, k int
	mode AlternatingMode
	data []byte
}

type altMarks struct {
	pos, neg, single [4]uint32
	np, nn, ns       int
}

// All-zero padding on the right. Two fictitious ones to the left make
// even a short initial interval a single positive prefix. Inner runs of
// length two cost two columns and need no negative prefix.
func altMark(src []byte, mode AlternatingMode) (v altMarks) {
	var x [4]uint32
	size := (len(src) + 3) / 4
	i := 0
	for ; len(src) >= 4; i++ {
		x[i] = binary.LittleEndian.Uint32(src)
		src = src[4:]
	}
	for h, b := range src {
		x[i] |= uint32(b) << (8 * h)
	}
	prev := ^uint32(0)
	for j := range size {
		w := x[j]
		if mode <= AltSingle {
			v.single[j] = w
			v.ns += bits.OnesCount32(w)
			continue
		}
		var next uint32
		if j+1 < size {
			next = x[j+1]
		}
		l, r := w<<1|prev>>31, w>>1|next<<31
		pos, neg := w&^r, w&^l
		if mode != AltRuns {
			pos &= l & (w<<2 | prev>>30)
			neg &= r & (w>>2 | next<<30)
			v.single[j] = (w &^ (l & r)) &^ (pos | neg)
			v.ns += bits.OnesCount32(v.single[j])
		}
		v.pos[j], v.neg[j] = pos, neg
		v.np += bits.OnesCount32(pos)
		v.nn += bits.OnesCount32(neg)
		prev = w
	}
	return v
}

func altPositive(k, j int) int {
	if j == 0 {
		return 0
	} // P_1 is B_0
	return k + j - 1
}

func (v *altMarks) appendRow(dst []byte, k int, mode AlternatingMode) int {
	n := v.np + v.nn + v.ns
	dst[0] = byte(n)
	header := 1
	if mode == AltSplit {
		dst[0], dst[1] = byte(v.np+v.ns), byte(v.nn)
		header = 2
	}
	data := dst[header : header+n]
	positive, negative, single, step := 0, 1, v.np+v.nn, 2
	if mode == AltSplit {
		negative, single, step = v.np+v.ns, v.np, 1
	}
	for j := range (k + 31) / 32 {
		for w := v.pos[j]; w != 0; w &= w - 1 {
			i := 32*j + bits.TrailingZeros32(w)
			if mode != AltRuns {
				i = altPositive(k, i)
			}
			data[positive] = byte(i)
			positive += step
		}
		for w := v.neg[j]; w != 0; w &= w - 1 {
			i := 32*j + bits.TrailingZeros32(w) - 1
			if mode == AltSplit {
				i = altPositive(k, i)
			}
			data[negative] = byte(i)
			negative += step
		}
		for w := v.single[j]; w != 0; w &= w - 1 {
			i := 32*j + bits.TrailingZeros32(w)
			if mode >= AltSeparate && single&1 != 0 {
				i += max(0, k-3)
			}
			data[single] = byte(i)
			single++
		}
	}
	return header + n
}

// PackAlternating accepts all binary rows, with no degree or ordering
// restriction. Its data slice contains no unused bytes after preparation.
func PackAlternating(a []int8, m, k int, mode AlternatingMode) (*Alternating, error) {
	if k < 1 || k > 128 || m <= 0 || m > len(a)/k || len(a) != m*k || m > int(^uint(0)>>1)/(k+3) || mode > AltShared {
		return nil, ErrShape
	}
	var rows []byte
	if k%8 == 0 {
		var err error
		rows, err = packOctets(a, m, k, false, true)
		if err != nil {
			return nil, err
		}
	} else {
		src, err := PackBinaryLUT(a, m, k, 8)
		if err != nil {
			return nil, err
		}
		rows = src.rows
	}
	step := (k + 7) / 8
	total := m
	if mode == AltSplit {
		total += m
	}
	for s := rows; len(s) != 0; s = s[step:] {
		v := altMark(s[:step], mode)
		total += v.np + v.nn + v.ns
	}
	data := make([]byte, total)
	at := 0
	for s := rows; len(s) != 0; s = s[step:] {
		v := altMark(s[:step], mode)
		at += v.appendRow(data[at:], k, mode)
	}
	return &Alternating{m: m, k: k, mode: mode, data: data}, nil
}

func (p *Alternating) Bytes() int { return len(p.data) }

// layout returns the number of table entries and the two row bases.
func (p *Alternating) layout() (words, even, odd int) {
	k := p.k
	switch p.mode {
	case AltIndex:
		return 0, 0, 0
	case AltSingle:
		return k, 0, 0
	case AltRuns:
		return 2*k - 1, k - 1, 0
	case AltSplit:
		return 2*k - 1, 0, 0
	case AltSeparate:
		return 3*k - 1 + max(0, k-3), k + max(0, k-3), 0
	default:
		return 2*k - 1 + max(0, k-3), max(0, k-3), 0
	}
}
func (p *Alternating) WorkLen4() int {
	n, _, _ := p.layout()
	return 2 * n
}

func altMinus(x uint64) uint64 { return roundAdd(^x, 0x0001000100010001, false) }

func (p *Alternating) makeTable(b []int8, w []uint32, base int) {
	var prefix uint64
	for j := range p.k {
		v := codeInput(b, j, false)
		prefix = roundAdd(prefix, v, false)
		if p.mode == AltRuns {
			putRoundEntry(w, base+j, prefix)
			if j < base {
				putRoundEntry(w, j, altMinus(prefix))
			}
			continue
		}
		putRoundEntry(w, base+j, v)
		if p.mode == AltSingle {
			continue
		}
		if j != 0 {
			putRoundEntry(w, base+p.k+j-1, prefix)
		}
		if p.mode >= AltSeparate && j < p.k-3 {
			putRoundEntry(w, j, altMinus(prefix))
		}
		if p.mode == AltSeparate {
			putRoundEntry(w, base-p.k+j, v)
		}
	}
}

// Intermediate sums are in (Z/65536Z)^4. Only the final sum is
// sign-extended. Its exact range is [-16384,16256] for k <= 128.
func (p *Alternating) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	_, even, odd := p.layout()
	if p.nativeAlternating(dst, b, w, even, odd) {
		return nil
	}
	if p.mode != AltIndex {
		p.makeTable(b, w, even)
	}
	data := p.data
	for i := range p.m {
		n, sub := int(data[0]), 0
		data = data[1:]
		if p.mode == AltSplit {
			sub = int(data[0])
			data = data[1:]
		}
		var v uint64
		for j, id := range data[:n] {
			var x uint64
			if p.mode == AltIndex {
				x = codeInput(b, int(id), false)
			} else {
				base := even
				if j&1 != 0 {
					base = odd
				}
				x = roundEntry(w, base+int(id))
			}
			v = roundAdd(v, x, false)
		}
		for _, id := range data[n : n+sub] {
			v = roundAdd(v, altMinus(roundEntry(w, int(id))), false)
		}
		projectStore(dst[4*i:], v)
		data = data[n+sub:]
	}
	return nil
}
