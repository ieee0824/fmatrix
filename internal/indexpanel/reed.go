//go:build !armprobe || (reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"bytes"
	"math/bits"

	"fmatrix/internal/arbor"
)

const (
	reedShort = -1
	reedLong  = -2
)

// After scattering, each cursor is a count in [0,128]. The first
// cursor[i] bytes of row[i] hold sorted IDs. Invalid lanes are empty.
func (b *sproutBlock) reedScatterGo(last int) {
	clear(b.cursor[:])
	for j, v := range b.mask[:last] {
		for ; v != 0; v &= v - 1 {
			i := bits.TrailingZeros32(v)
			b.row[i][b.cursor[i]] = byte(j)
			b.cursor[i]++
		}
	}
}

// The same decision as ribRows.greedy on an isolated block. For one
// row the line header pays only at width >= 4. For two or more rows
// of positive equal width the group always beats separate headers.
func (b *sproutBlock) reedStep(i, n, w int) ribStep {
	s := ribStep{n: 1, w: byte(w)}
	if w > 8 {
		return s
	}
	j := i + 1
	for j < n && b.cursor[j] == uint32(w) && bytes.Equal(b.row[i][:w], b.row[j][:w]) {
		j++
	}
	if j > i+1 {
		s.n, s.k = byte(j-i), ribCopy
	} else if w > 0 {
		for j < min(i+4, n) && b.cursor[j] == uint32(w) {
			j++
		}
		s.n = byte(j - i)
		if j > i+1 || w >= 4 {
			s.k = ribLine
			if w&3 != 0 && ((j-i)*w)&3 == 0 {
				s.k = ribAcross
			}
		}
	}
	return s
}

// A negative head reports insufficient space or a 128-ID row that
// requires unsigned headers throughout the matrix. Raw is the number
// of IDs before grouping and checks the caller's reservation. ID 255
// is unused. After a successful nonempty range, int32(mask[255]) is
// the final group's row count, negated for a repeated group.
func (b *sproutBlock) reedEmitGo(dst []byte, n int) (head, trail, raw int) {
	return b.reedEmitRangeGo(dst, 0, n)
}

func (b *sproutBlock) reedEmitRangeGo(dst []byte, first, n int) (head, trail, raw int) {
	lo, hi := 0, len(dst)
	last := 0
	n += first
	for i := first; i < n; {
		w := int(b.cursor[i])
		if w >= 128 {
			return reedLong, 0, 0
		}
		s := b.reedStep(i, n, w)
		count, extra := int(s.n), 0
		last = count
		raw += count * w
		if s.k == ribCopy {
			last = -count
			count, extra = 1, 1
		}
		if hi-lo <= count*w+extra {
			return reedShort, 0, 0
		}
		hi--
		dst[hi] = s.header()
		if s.k == ribCopy {
			hi--
			dst[hi] = s.n
		}
		k := w &^ 3
		if s.k == ribAcross {
			k = w
		}
		for j := range count {
			v := &b.row[i+j]
			lo += copy(dst[lo:], v[:k])
			for _, id := range v[k:w] {
				hi--
				dst[hi] = id
			}
		}
		i += int(s.n)
	}
	b.mask[255] = uint32(last)
	return lo, len(dst) - hi, raw
}

func (b *sproutBlock) reedEmit(dst []byte, n int) (int, int, int) {
	return b.reedEmitRange(dst, 0, n)
}

func (b *sproutBlock) reedWrite(a []int8, m int, r *arbor.Recipe, dst []byte, native bool) (head, trail, raw int, valid bool) {
	last := 128 + r.Count()
	for i := 0; i < m; i += 32 {
		n := min(32, m-i)
		if !b.sproutBuild(a[128*i:], n, SproutSized, r) {
			return 0, 0, 0, false
		}
		b.reedScatter(last)
		out := dst[head : len(dst)-trail]
		var h, t, u int
		if native {
			h, t, u = b.reedEmit(out, n)
		} else {
			h, t, u = b.reedEmitGo(out, n)
		}
		if h < 0 {
			return h, 0, 0, true
		}
		head += h
		trail += t
		raw += u
	}
	return head, trail, raw, true
}

// PackReed builds a Ribbon using the greedy rule independently within
// each 32-row block. Hint is the pre-grouping term count, as for PackRibbon.
// A correct hint reserves at most start+m+hint bytes once. Bytes reports
// the encoded length, which can be smaller than that backing allocation.
func PackReed(a []int8, m, k int, r *arbor.Recipe, hint int) (*Ribbon, error) {
	return packReed(a, m, k, r, hint, true)
}

// PackReedGo keeps the same transpose, merge and scatter as PackReed,
// but chooses and writes each group in Go even on the ARM probe.
func PackReedGo(a []int8, m, k int, r *arbor.Recipe, hint int) (*Ribbon, error) {
	return packReed(a, m, k, r, hint, false)
}

func packReed(a []int8, m, k int, r *arbor.Recipe, hint int, native bool) (*Ribbon, error) {
	if m <= 0 || k != 128 || m > len(a)/128 || len(a) != m*128 ||
		m > (int(^uint(0)>>1)-512)/700 || !r.Valid(128, arbor.Center) {
		return nil, ErrShape
	}
	var block sproutBlock
	d := 2 * r.Count()
	start := (17 + d + 3) &^ 3
	signed := true
	recount := hint < 0 || hint > 128*m
	for {
		if recount {
			size, _, ok := block.transform(a, m, SproutTwice, r, nil)
			if !ok {
				return nil, ErrShape
			}
			hint = size - m
		}
		reserve := m + hint
		if !recount && (d > 0 || hint < 128) {
			// At most hint nonempty rows. Each block has at most one
			// more empty run than nonempty rows, at two bytes per run.
			// A valid nonempty recipe rules out an unsigned 128-ID row.
			reserve = min(reserve, 4*hint+2*((m+31)/32))
		}
		buf := make([]byte, start+reserve)
		var head, trail, raw int
		var ok bool
		if signed {
			head, trail, raw, ok = block.reedWrite(a, m, r, buf[start:], native)
			if !ok {
				return nil, ErrShape
			}
			if head == reedLong {
				signed = false
			}
		}
		if !signed {
			// A late 128-ID row conflicts with the signed jump table.
			// Restart in the same allocation with unsigned headers.
			head, trail, ok = block.transform(a, m, SproutSized, r, buf[start:])
			if !ok {
				return nil, ErrShape
			}
			raw = head + trail - m
		}
		if head == reedShort {
			if recount {
				return nil, ErrShape
			}
			recount = true
			continue
		}
		used := start + head + trail
		if hint > raw {
			// Do not retain a gross overestimate supplied by the caller.
			out := make([]byte, used)
			copy(out[start:], buf[start:start+head])
			copy(out[start+head:], buf[len(buf)-trail:])
			buf = out
		} else if used < len(buf) {
			// Only the high stream moves. Its source can overlap its
			// destination and all input IDs have already been consumed.
			copy(buf[start+head:used], buf[len(buf)-trail:])
			buf = buf[:used]
		}
		buf[0] = r[0]
		copy(buf[1:1+d], r[arbor.Header:])
		copy(buf[1+d:17+d], r[2:18])
		return &Ribbon{Quads{buf, m, start, QuadsJump}, signed}, nil
	}
}
