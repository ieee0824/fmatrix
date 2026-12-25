//go:build armprobe || chainbench

package blockdot

import (
	"math/bits"
	"slices"
)

// A token is one absolute slot with a particular pair of signed weights.
// The same slot can supply several tokens with disjoint row sets. Within
// each class all tokens have *exactly* the same nonempty row set, so that
// set's first row contains every required weight. No dense copy is needed.
type incidenceClass struct {
	rows, slots []uint16
	next        int // one-based collision chain, zero terminates it
}

type incidenceIndex struct {
	bucket  []int
	classes []incidenceClass
}

func sameRows(rows []uint16, sorted []uint32) bool {
	if len(rows) != len(sorted) {
		return false
	}
	for j, v := range sorted {
		if rows[j] != uint16(v) {
			return false
		}
	}
	return true
}

func (s *incidenceIndex) intern(sorted []uint32, slot uint16) bool {
	// Only the low halves (row indices) define the class. The hash is
	// never used to decide equality, including on a one-bucket table.
	h := uint32(2166136261)
	for _, v := range sorted {
		h = (h ^ uint32(uint16(v))) * 16777619
	}
	j := int(h^(h>>16)) & (len(s.bucket) - 1)
	for n := s.bucket[j]; n != 0; {
		x := &s.classes[n-1]
		if sameRows(x.rows, sorted) {
			x.slots = append(x.slots, slot)
			return true
		}
		n = x.next
	}
	if len(s.classes) == 1<<16 {
		return false
	}
	rows := make([]uint16, len(sorted))
	for i, v := range sorted {
		rows[i] = uint16(v)
	}
	s.classes = append(s.classes, incidenceClass{rows: rows, slots: []uint16{slot}, next: s.bucket[j]})
	s.bucket[j] = len(s.classes)
	return true
}

// Scan a pair of columns at a time. Sort nonzero (coefficient,row)
// postings, not the m*k input. Common binary columns are already sorted.
func findIncidences(src []int8, m, k int) ([]incidenceClass, error) {
	s := incidenceIndex{bucket: make([]int, 1<<bits.Len(uint(m)))}
	hits := make([]uint32, 0, m)
	for u := range k / 2 {
		hits = hits[:0]
		j := 2*(u&^1) + (u & 1)
		var prev uint32
		ordered := true
		for i := range m {
			off := i*k + j
			v := uint32(uint8(src[off]))<<16 | uint32(uint8(src[off+2]))<<24
			if v == 0 {
				continue
			}
			if v < prev {
				ordered = false
			}
			prev = v
			hits = append(hits, v|uint32(i))
		}
		if !ordered {
			slices.Sort(hits)
		}
		for lo := 0; lo < len(hits); {
			hi := lo + 1
			for hi < len(hits) && hits[hi]>>16 == hits[lo]>>16 {
				hi++
			}
			if !s.intern(hits[lo:hi], uint16(u)) {
				return nil, ErrShape
			}
			lo = hi
		}
	}
	return s.classes, nil
}
