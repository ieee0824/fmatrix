//go:build !armprobe || (sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"math/bits"

	"fmatrix/internal/arbor"
)

// Each mode builds the same immutable QuadsJump plan. The sizing
// hint is ignored except in SproutSized, where it is never trusted.
type SproutMode byte

const (
	SproutScalar SproutMode = iota
	SproutStripe
	SproutBlock
	SproutSweep
	SproutTwice
	SproutSized
)

// The layout is also used in the ARM helpers. Each row has at most
// 128 active IDs because no two active sums overlap on this row.
type sproutBlock struct {
	mask   [256]uint32
	cursor [32]uint32
	row    [32][128]byte
}

func (b *sproutBlock) scalarTranspose(a []int8, n int, r *arbor.Recipe) bool {
	clear(b.mask[:128])
	for i := range n {
		for j, v := range a[128*i : 128*i+128] {
			if uint8(v) > 1 {
				return false
			}
			b.mask[j] |= uint32(v) << i
		}
	}
	live := uint32(1)<<n - 1
	for j := range 128 {
		if r.Flipped(j) {
			b.mask[j] ^= live
		}
	}
	return true
}

func (b *sproutBlock) scalarMerge(r *arbor.Recipe) {
	for h := range r.Count() {
		x, y := r.Pair(h)
		z := b.mask[x] & b.mask[y]
		b.mask[x] ^= z
		b.mask[y] ^= z
		b.mask[128+h] = z
	}
}

// Non-ARM builds use row-relative offsets in b.cursor. A single
// combined range check precedes all writes to the caller's buffer.
func (b *sproutBlock) scalarEmit(dst []byte, n, last int) (int, int, bool) {
	clear(b.cursor[:])
	for j, v := range b.mask[:last] {
		for ; v != 0; v &= v - 1 {
			i := bits.TrailingZeros32(v)
			b.row[i][b.cursor[i]] = byte(j)
			b.cursor[i]++
		}
	}
	lo, hi := 0, len(dst)
	for i := range n {
		t := int(b.cursor[i])
		if hi-lo <= t {
			return 0, 0, false
		}
		k := t &^ 3
		lo += copy(dst[lo:], b.row[i][:k])
		hi--
		dst[hi] = byte(t)
		for _, v := range b.row[i][k:t] {
			hi--
			dst[hi] = v
		}
	}
	return lo, len(dst) - hi, true
}

func (b *sproutBlock) transform(a []int8, m int, mode SproutMode, r *arbor.Recipe, dst []byte) (head, trail int, valid bool) {
	last := 128 + r.Count()
	countOnly := dst == nil
	for i := 0; i < m; i += 32 {
		n := min(32, m-i)
		if !b.sproutBuild(a[128*i:], n, mode, r) {
			return 0, 0, false
		}
		if countOnly {
			head += n + b.sproutCount(last)
			continue
		}
		h, t, ok := b.sproutEmit(dst[head:len(dst)-trail], n, last, mode)
		if !ok {
			return -1, 0, true
		}
		head += h
		trail += t
	}
	return head, trail, true
}

// PackSprout converts a binary matrix directly to positive IDs. An
// underestimated reservation restarts in two-pass mode. Oversized
// guesses cannot allocate beyond the worst-case number of terms and
// are trimmed before the plan is returned.
func PackSprout(a []int8, m, k int, mode SproutMode, r *arbor.Recipe, hint int) (*Quads, error) {
	if m <= 0 || k != 128 || m > len(a)/128 || len(a) != m*128 || m > (int(^uint(0)>>1)-512)/129 ||
		mode > SproutSized || !r.Valid(128, arbor.Center) {
		return nil, ErrShape
	}
	var block sproutBlock
	start := (17 + 2*r.Count() + 3) &^ 3
	reserve := max(m, 65*m-11*r.Count())
	if mode == SproutSized {
		if hint >= 0 && hint <= 128*m {
			reserve = m + hint
		} else {
			mode = SproutTwice
		}
	}

	for {
		if mode == SproutTwice {
			var ok bool
			reserve, _, ok = block.transform(a, m, mode, r, nil)
			if !ok {
				return nil, ErrShape
			}
		}
		buf := make([]byte, start+reserve)
		lo, trail, valid := block.transform(a, m, mode, r, buf[start:])
		if !valid {
			return nil, ErrShape
		}
		if lo < 0 {
			if mode == SproutTwice {
				return nil, ErrShape
			}
			mode = SproutTwice
			continue
		}
		if mode <= SproutSweep || lo+trail != reserve {
			next := make([]byte, start+lo+trail)
			copy(next[start:], buf[start:start+lo])
			copy(next[start+lo:], buf[len(buf)-trail:])
			buf = next
		}
		buf[0] = r[0]
		d := 2 * r.Count()
		copy(buf[1:1+d], r[arbor.Header:])
		copy(buf[1+d:17+d], r[2:18])
		return &Quads{buf, m, start, QuadsJump}, nil
	}
}
