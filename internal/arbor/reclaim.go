//go:build !armprobe

package arbor

import "math/bits"

// ReclaimPrefix fits the longest original-order prefix of extra into the
// 255 non-bias entries of a 2 KiB table. The input is m binary rows of
// width MaxK, a centered recipe, and up to 256 zero-based pairs x < y of
// old IDs. Each pair must occur in at least one row after the preceding
// pairs have consumed their inputs, including pairs after the cutoff.
//
// Each returned triple x,y,z uses one-based table positions. Read x and y
// before writing z, which may be either input. Slot zero is the bias.
// Before and after count terms in the original and accepted plans. A valid
// zero-length prefix succeeds. The result is tied to this left operand,
// unlike the base recipe, but may be reused for different right operands.
func ReclaimPrefix(a []int8, m int, base *Recipe, extra []byte) (program []byte, before, after int, ok bool) {
	if m <= 0 || m > len(a)/MaxK || len(a) != m*MaxK || !base.Valid(MaxK, Center) ||
		len(extra)%2 != 0 || len(extra) > 2*extendLimit {
		return nil, 0, 0, false
	}
	last := MaxK + base.Count()
	for i := 0; i < len(extra); i += 2 {
		if extra[i] >= extra[i+1] || int(extra[i+1]) >= last {
			return nil, 0, 0, false
		}
	}

	var flipped [MaxK]byte
	nflip := 0
	for j := range MaxK {
		if base.Flipped(j) {
			flipped[nflip] = byte(j)
			nflip++
		}
	}
	// Keep only 64 rows at a time. New pairs can never be children,
	// so we can count their uses and discard their output bitsets.
	var block [extendIDs]uint64
	var freq [extendIDs]int
	var uses [extendLimit]int
	n := len(extra) / 2
	for lo := 0; lo < m; lo += 64 {
		end := min(lo+64, m)
		if !extendBlock(&block, a[lo*MaxK:end*MaxK]) {
			return nil, 0, 0, false
		}
		valid := ^uint64(0) >> (64 - (end - lo))
		for _, j := range flipped[:nflip] {
			block[j] ^= valid
		}
		for j := range base.Count() {
			x, y := base.Pair(j)
			hit := block[x] & block[y]
			block[x] ^= hit
			block[y] ^= hit
			block[MaxK+j] = hit
		}
		for j, rowset := range block[:last] {
			freq[j] += bits.OnesCount64(rowset)
		}
		for j := range n {
			x, y := extra[2*j], extra[2*j+1]
			hit := block[x] & block[y]
			block[x] ^= hit
			block[y] ^= hit
			uses[j] += bits.OnesCount64(hit)
		}
	}
	for _, count := range uses[:n] {
		if count == 0 {
			return nil, 0, 0, false
		}
	}

	// Bit j represents slot j+1, including never-used old IDs and
	// any slots beyond the last old ID. Never offer the padding bit.
	var free [(extendIDs + 63) / 64]uint64
	for j, count := range freq {
		before += count
		if count == 0 {
			free[j/64] |= uint64(1) << (j % 64)
		}
	}
	after = before
	var target [extendLimit]byte
	k := 0
	for j, count := range uses[:n] {
		// A retiring input and an earlier hole compete on equal terms.
		// Since all uses are positive, no later pair can read this old
		// ID after retirement. New results stay live to the end.
		for _, v := range extra[2*j : 2*j+2] {
			freq[v] -= count
			if freq[v] == 0 {
				free[v/64] |= uint64(1) << (v % 64)
			}
		}
		for word := range free {
			mask := free[word]
			if mask != 0 {
				target[j] = byte(64*word + bits.TrailingZeros64(mask) + 1)
				free[word] = mask & (mask - 1)
				break
			}
		}
		if target[j] == 0 {
			break
		}
		after -= count
		k++
	}
	if k == 0 {
		return nil, before, after, true
	}
	program = make([]byte, 3*k)
	for i, z := range target[:k] {
		program[3*i], program[3*i+1], program[3*i+2] = extra[2*i]+1, extra[2*i+1]+1, z
	}
	return program, before, after, true
}
