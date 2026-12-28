//go:build !armprobe

package arbor

import (
	"encoding/binary"
	"errors"
	"math/bits"
	"unsafe"
)

const (
	extendIDs   = 2*MaxK - 1
	extendLimit = 256
	extendMin   = 11
)

// ExtendSized continues a centered DesignSized result on the same input.
// Only a full 128-column dictionary is extended. Other valid shapes return
// no pairs and the original count. Pairs in extra are consecutive bytes
// (x, y), x < y <= 254. New IDs start at 255 and cannot be children.
// The exact term count after applying all len(extra)/2 pairs is returned.
//
// Replay checks the binary input, recipe structure and term count. It does
// not re-run the original design search to authenticate its choices.
func ExtendSized(a []int8, m, k int, base *Recipe, terms int) (extra []byte, after int, err error) {
	if k < 1 || k > MaxK || m <= 0 || m > len(a)/k || len(a) != m*k {
		return nil, 0, errors.New("arbor: invalid dimensions")
	}
	if !base.Valid(k, Center) || terms < 0 || terms > len(a) {
		return nil, 0, errors.New("arbor: invalid centered plan")
	}
	var s extendState
	if err = s.replay(a, m, k, base, terms); err != nil {
		return nil, 0, err
	}
	if k+base.Count() != extendIDs || terms < 2*extendMin {
		return nil, terms, nil
	}
	var live [extendIDs]byte
	n, largest := 0, 0
	for id, count := range s.freq {
		if count >= extendMin {
			live[n] = byte(id)
			n++
			largest = max(largest, count)
		}
	}
	if largest <= 65535 {
		extra, after = extendPairs[uint16](&s, live[:n], terms)
	} else {
		extra, after = extendPairs[int](&s, live[:n], terms)
	}
	return extra, after, nil
}

// Only old positive IDs need row sets. A selected extension consumes two
// inputs and never introduces a new candidate, so no output plane is needed.
type extendState struct {
	rows [extendIDs][]uint64
	freq [extendIDs]int
}

func (s *extendState) replay(a []int8, m, k int, base *Recipe, terms int) error {
	last := k + base.Count()
	full := last == extendIDs && terms >= 2*extendMin
	if full {
		words := (m-1)/64 + 1
		data := make([]uint64, extendIDs*words)
		for j := range s.rows {
			s.rows[j], data = data[:words:words], data[words:]
		}
	}
	var block [extendIDs]uint64
	for lo := 0; lo < m; lo += 64 {
		n := min(m-lo, 64)
		part := a[lo*k : (lo+n)*k]
		if k == MaxK {
			if !extendBlock(&block, part) {
				return errors.New("arbor: not binary")
			}
		} else {
			clear(block[:k])
			for row := range n {
				for j, x := range part[row*k : row*k+k] {
					if uint8(x) > 1 {
						return errors.New("arbor: not binary")
					}
					block[j] |= uint64(x) << row
				}
			}
		}
		valid := ^uint64(0) >> (64 - n)
		for j := range k {
			if base.Flipped(j) {
				block[j] ^= valid
			}
		}
		for j := range base.Count() {
			x, y := base.Pair(j)
			both := block[x] & block[y]
			block[x] ^= both
			block[y] ^= both
			block[k+j] = both
		}
		for j, v := range block[:last] {
			s.freq[j] += bits.OnesCount64(v)
			if full {
				s.rows[j][lo>>6] = v
			}
		}
	}
	for _, n := range s.freq[:last] {
		terms -= n
	}
	if terms != 0 {
		return errors.New("arbor: inconsistent centered term count")
	}
	return nil
}

// Transpose up to 64 rows of 128 bytes. Pack eight rows into the eight
// bits of each byte, then transpose the 8x8 grid of bytes. The unshifted
// OR checks every high bit, even in the last row of a partial block.
func extendBlock(block *[extendIDs]uint64, a []int8) bool {
	// The read-only view preserves the exact byte representation of int8.
	src := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(a))), len(a))
	var invalid uint64
	for col := 0; col < MaxK; col += 8 {
		var lane [8]uint64
		for row := 0; row < len(src)/MaxK; row++ {
			u := binary.LittleEndian.Uint64(src[row*MaxK+col:])
			invalid |= u
			lane[row>>3] |= u << (row & 7)
		}
		for j := 0; j < 8; j += 2 {
			lane[j], lane[j+1] = extendSwap(lane[j], lane[j+1], 8, 0x00ff00ff00ff00ff)
		}
		for _, j := range [...]int{0, 1, 4, 5} {
			lane[j], lane[j+2] = extendSwap(lane[j], lane[j+2], 16, 0x0000ffff0000ffff)
		}
		for j := range 4 {
			block[col+j], block[col+j+4] = extendSwap(lane[j], lane[j+4], 32, 0xffffffff)
		}
	}
	return invalid&0xfefefefefefefefe == 0
}

func extendSwap(a, b uint64, shift uint, mask uint64) (uint64, uint64) {
	t := ((a >> shift) ^ b) & mask
	return a ^ (t << shift), b ^ t
}

// Four bytes per candidate for the usual case. The int path also works
// when a single ID occurs in more than 65535 rows.
type extendOffer[N uint16 | int] struct {
	count N
	x, y  byte
}

func (a extendOffer[N]) better(b extendOffer[N]) bool {
	if a.count != b.count {
		return a.count > b.count
	}
	return a.x < b.x || a.x == b.x && a.y < b.y
}

// Heap updates only decrease a key or replace the root. Return whether
// the original root moved, so an updated winner need not be counted again.
func extendDown[N uint16 | int](h []extendOffer[N], i int) bool {
	start, v := i, h[i]
	for {
		child := i*2 + 1
		if child >= len(h) {
			break
		}
		if child+1 < len(h) && h[child+1].better(h[child]) {
			child++
		}
		if !h[child].better(v) {
			break
		}
		h[i] = h[child]
		i = child
	}
	h[i] = v
	return i != start
}

func extendCommon(a, b []uint64) int {
	n := 0
	for j, v := range a {
		n += bits.OnesCount64(v & b[j])
	}
	return n
}

func extendPairs[N uint16 | int](s *extendState, live []byte, terms int) ([]byte, int) {
	h := make([]extendOffer[N], 0, len(live)*(len(live)-1)/2)
	for i, x := range live {
		for _, y := range live[i+1:] {
			if count := extendCommon(s.rows[x], s.rows[y]); count >= extendMin {
				h = append(h, extendOffer[N]{N(count), x, y})
			}
		}
	}
	return extendFromOffers(s, h, terms)
}

// Both replay and the integrated search supply exact initial frequencies.
func extendFromOffers[N uint16 | int](s *extendState, h []extendOffer[N], terms int) ([]byte, int) {
	for i := len(h)/2 - 1; i >= 0; i-- {
		extendDown(h, i)
	}
	var changed [extendIDs]bool
	out := make([]byte, 0, 2*min(len(h), extendLimit))
	for len(h) > 0 && len(out) < 2*extendLimit {
		top := h[0]
		x, y := top.x, top.y
		n := int(top.count)
		// All old frequencies are upper bounds. An unchanged pair has
		// its exact initial count. Exhausted endpoints need no rescan.
		if min(s.freq[x], s.freq[y]) < extendMin {
			n = 0
		} else if changed[x] || changed[y] {
			n = extendCommon(s.rows[x], s.rows[y])
			if n >= extendMin && n < int(top.count) {
				h[0].count = N(n)
				if extendDown(h, 0) {
					continue
				}
			}
		}
		if n >= extendMin {
			out = append(out, x, y)
			terms -= n
			s.freq[x] -= n
			s.freq[y] -= n
			changed[x], changed[y] = true, true
			a, b := s.rows[x], s.rows[y]
			for j, v := range a {
				both := v & b[j]
				a[j] ^= both
				b[j] ^= both
			}
		}
		h[0] = h[len(h)-1]
		h = h[:len(h)-1]
		if len(h) > 0 {
			extendDown(h, 0)
		}
	}
	return out, terms
}
