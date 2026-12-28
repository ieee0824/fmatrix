//go:build !armprobe || (unfoldprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"bytes"
	"math/bits"

	"fmatrix/internal/arbor"
)

type unfoldMode byte

const (
	unfoldFree unfoldMode = iota
	unfoldOne
	unfoldBank
)

// PackUnfold optimizes RibbonExpand independently on each run of 32
// rows. Hint is the term count before expanding any sums. On an exact
// hint the backing store needs at most start+m+hint+floor(3*m/4) bytes.
func PackUnfold(a []int8, m, k int, r *arbor.Recipe, hint int) (*Ribbon, error) {
	return packUnfold(a, m, k, r, hint, unfoldFree)
}

// PackUnfoldOne only allows a single split per row. Each group keeps
// at least one original width so the header savings pay for all splits.
// An exact hint needs at most start+m+hint bytes.
func PackUnfoldOne(a []int8, m, k int, r *arbor.Recipe, hint int) (*Ribbon, error) {
	return packUnfold(a, m, k, r, hint, unfoldOne)
}

// PackUnfoldBank carries unused bytes forward between blocks. If a
// block would exceed the cumulative unexpanded size, only that block
// is planned again with the one-split rule. This retains the same
// reservation as PackUnfoldOne without rereading any input rows.
func PackUnfoldBank(a []int8, m, k int, r *arbor.Recipe, hint int) (*Ribbon, error) {
	return packUnfold(a, m, k, r, hint, unfoldBank)
}

// Non-nil gain gives the number of additional leaves of an ID, capped
// at seven. A nil table means at most one extra term per row. Bit 7
// represents width 1, bit 0 width 8. Scattered IDs are sorted.
func unfoldWidths(row []byte, gain *[255]byte) uint32 {
	t := len(row)
	if gain == nil {
		return (0x80 | uint32(row[t-1]>>7)<<6) >> uint(t-1)
	}
	u := t
	for i := t - 1; i >= 0 && u < 8 && row[i] >= 128; i-- {
		u += int(gain[row[i]])
	}
	return uint32(0xff) >> uint(t-1) &^ (uint32(0xff) >> uint(u))
}

// Mask is dead after reedScatter. Reuse it for prefix costs, steps
// (count, width, kind in successive bytes) and width intersections.
// Ties favor a regular header, then fewer rows, then a repeat, exactly
// as in ribRows.dp. After reversing the chain, step[i] starts at row i.
func (b *sproutBlock) unfoldPlan(n int, gain *[255]byte) int {
	cost, step, widths := b.mask[:33], b.mask[33:66], b.mask[66:98]
	cost[0] = 0
	raw, run := 0, 1
	for i := range n {
		t := int(b.cursor[i])
		if t >= 128 {
			return reedLong
		}
		raw += t
		best := cost[i] + uint32(normalCost(t))
		move := uint32(1 | t<<8)
		widths[i] = 0
		if t > 0 && t <= 8 {
			if t >= 4 {
				best = cost[i] + uint32(14+ribUnits(t))
				move |= uint32(ribLine) << 16
			}
			options := unfoldWidths(b.row[i][:t], gain)
			widths[i] = options
			for j := i - 1; j >= max(0, i-3); j-- {
				options &= widths[j]
				if options == 0 {
					break
				}
				w := bits.LeadingZeros32(options) - 23
				h := i + 1 - j
				c, kind := ribGroup(h, w, true)
				if total := cost[j] + uint32(c); total < best {
					best = total
					move = uint32(h|w<<8) | uint32(kind)<<16
				}
			}
		}
		if t <= 8 && i > 0 && b.cursor[i-1] == uint32(t) && bytes.Equal(b.row[i-1][:t], b.row[i][:t]) {
			run++
			if total := cost[i+1-run] + uint32(14+ribUnits(t)+3*run); total < best {
				best = total
				move = uint32(run|t<<8) | uint32(ribCopy)<<16
			}
		} else {
			run = 1
		}
		cost[i+1], step[i+1] = best, move
	}
	for next := step[n]; n > 0; {
		n -= int(byte(next))
		next, step[n] = step[n], next
	}
	return raw
}

func (b *sproutBlock) unfoldEmit(dst []byte, n int, r *arbor.Recipe) (head, trail int) {
	lo, hi := 0, len(dst)
	var tmp [8]byte
	for i := 0; i < n; {
		move := b.mask[33+i]
		s := ribStep{n: byte(move), w: byte(move >> 8), k: byte(move >> 16)}
		h, w, extra := int(s.n), int(s.w), 0
		if s.k == ribCopy {
			h, extra = 1, 1
		}
		if hi-lo <= h*w+extra {
			return reedShort, 0
		}
		hi--
		dst[hi] = s.header()
		if extra != 0 {
			hi--
			dst[hi] = s.n
		}
		k := w &^ 3
		if s.k == ribAcross {
			k = w
		}
		for j := i; j < i+h; j++ {
			v := b.row[j][:b.cursor[j]]
			if len(v) < w {
				if w <= 8 {
					v = ribOpen(&tmp, v, w, r)
				} else {
					// Only the single optional tail split can reach this case.
					unfoldSplit(&b.row[j], len(v), r)
					v = b.row[j][:w]
				}
			}
			lo += copy(dst[lo:], v[:k])
			for _, x := range v[k:w] {
				hi--
				dst[hi] = x
			}
		}
		i += int(s.n)
	}
	return lo, len(dst) - hi
}

func (b *sproutBlock) unfoldWrite(a []int8, m int, r *arbor.Recipe, dst []byte, mode unfoldMode) (head, trail, raw int, valid bool) {
	var table [255]byte
	var gain *[255]byte
	if mode != unfoldOne && mode < unfoldPad3 {
		for j := range r.Count() {
			x, y := r.Pair(j)
			table[128+j] = min(7, 1+table[x]+table[y])
		}
		gain = &table
	}
	last := 128 + r.Count()
	for i := 0; i < m; i += 32 {
		n := min(32, m-i)
		if !b.sproutBuild(a[128*i:], n, SproutSized, r) {
			return 0, 0, 0, false
		}
		b.reedScatter(last)
		out := dst[head : len(dst)-trail]
		if mode >= unfoldPad3 {
			extra := b.unfoldRoundTails(n, r, mode)
			h, u, t := b.reedEmit(out, n)
			if h < 0 {
				return h, 0, 0, true
			}
			head += h
			trail += u
			raw += t - extra
			continue
		}
		var t int
		if mode >= unfoldPrice {
			t = b.unfoldPricePlan(n, gain, mode)
		} else {
			t = b.unfoldPlan(n, gain)
		}
		if t < 0 {
			return t, 0, 0, true
		}
		h, u := b.unfoldEmit(out, n, r)
		if mode == unfoldBank {
			limit := i + n + raw + t - head - trail
			if h+u > limit || (h < 0 && len(out) >= limit) {
				// Neither emitter nor planner modifies the sorted rows.
				// Both write positions still point to uncommitted space.
				// A short buffer below limit could be a wrong hint:
				// recount in that case to keep the plan independent of it.
				b.unfoldPlan(n, nil)
				h, u = b.unfoldEmit(out, n, r)
			}
		}
		if h < 0 {
			return h, 0, 0, true
		}
		head += h
		trail += u
		raw += t
	}
	return head, trail, raw, true
}

func unfoldReserve(m, hint, d int, mode unfoldMode) int {
	reserve := m + hint
	if d != 0 && mode >= unfoldPad3 {
		// At most one split per eligible row of length >=3.
		reserve += min(m, hint/3)
	} else if d != 0 && mode >= unfoldPrice {
		// Tested on every short width pattern, allowing every row
		// exactly the width of the chosen group. Wider options in
		// subgroups can only make the competing partitions cheaper.
		return reserve + min(5*m/2, 2*hint)
	} else if mode == unfoldFree && d != 0 {
		// A winning positive-width group adds at most n-1 bytes
		// beyond its n individual headers and unexpanded IDs.
		reserve += 3 * m / 4
	}
	if d != 0 || hint < 128 {
		// Each positive group fits in 2 bytes per original term.
		// Empty runs need at most two bytes each. With no pairs a
		// possible width-128 row requires unsigned headers instead.
		reserve = min(reserve, 4*hint+2*((m+31)/32))
	}
	return reserve
}

func packUnfold(a []int8, m, k int, r *arbor.Recipe, hint int, mode unfoldMode) (*Ribbon, error) {
	if m <= 0 || k != 128 || m > len(a)/128 || len(a) != 128*m || m > (int(^uint(0)>>1)-512)/700 || !r.Valid(128, arbor.Center) {
		return nil, ErrShape
	}
	var b sproutBlock
	d := 2 * r.Count()
	start := (17 + d + 3) &^ 3
	signed := true
	recount := hint < 0 || hint > 128*m
	for {
		if recount {
			size, _, ok := b.transform(a, m, SproutTwice, r, nil)
			if !ok {
				return nil, ErrShape
			}
			hint = size - m
		}
		buf := make([]byte, start+unfoldReserve(m, hint, d, mode))
		var head, trail, raw int
		var ok bool
		if signed {
			head, trail, raw, ok = b.unfoldWrite(a, m, r, buf[start:], mode)
			if !ok {
				return nil, ErrShape
			}
			signed = head != reedLong
		}
		if !signed {
			head, trail, ok = b.transform(a, m, SproutSized, r, buf[start:])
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
			out := make([]byte, used)
			copy(out[start:], buf[start:start+head])
			copy(out[start+head:], buf[len(buf)-trail:])
			buf = out
		} else if used < len(buf) {
			copy(buf[start+head:used], buf[len(buf)-trail:])
			buf = buf[:used]
		}
		buf[0] = r[0]
		copy(buf[1:1+d], r[arbor.Header:])
		copy(buf[1+d:17+d], r[2:18])
		return &Ribbon{Quads{buf, m, start, QuadsJump}, signed}, nil
	}
}
