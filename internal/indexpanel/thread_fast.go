//go:build !armprobe || (threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import "fmatrix/internal/arbor"

// PackThreadFast keeps the same contract as PackThread. Whole groups go
// through the block encoder. Only the last group can change when a new
// block arrives, so neither a per-row plan nor a second packed stream is
// required.
func PackThreadFast(a []int8, m, k int, r *arbor.Recipe, hint int) (*Ribbon, error) {
	return packThread(a, m, k, r, hint, true)
}

// In fast mode p.n describes a group already in the output. Compare only
// its live IDs. A singleton or a copy stores exactly one ordinary row.
func (p *threadWriter) sameLast(v *[128]byte) bool {
	w := p.w
	k := w &^ 3
	for j := 0; j < k; j++ {
		if p.buf[p.lo-k+j] != v[j] {
			return false
		}
	}
	for j := k; j < w; j++ {
		if p.buf[p.hi+w-1-j] != v[j] {
			return false
		}
	}
	return true
}

// The first row matched. Consume at most 255-old rows and patch the
// count in place. Turning a singleton into a copy needs one extra byte,
// moving at most three tail bytes and leaving the low stream untouched.
func (p *threadWriter) extendCopy(b *sproutBlock, n, old int) int {
	w := p.w
	tail := w & 3
	if !p.repeat {
		if p.hi == p.lo {
			return -1
		}
		copy(p.buf[p.hi-1:], p.buf[p.hi:p.hi+tail])
		p.hi--
		p.buf[p.hi+tail+1] = byte(-34 - w)
	}
	i := 1
	for end := min(n, 255-old); i < end && int(b.cursor[i]) == w; i++ {
		j := 0
		for j < w && b.row[i][j] == b.row[0][j] {
			j++
		}
		if j != w {
			break
		}
	}
	p.buf[p.hi+tail] = byte(old + i)
	p.terms += i * w
	if i == n && old+i < 255 {
		p.n, p.repeat = old+i, true
	}
	return i
}

// Only a width match without an active copy can reach this point.
// Decode at most three old rows, extend to at most four, and re-emit.
// In particular a 2x2 cross changes back to a 3x2 line if a fourth row
// is unavailable. Simply increasing the header would misframe the data.
func (p *threadWriter) extendLine(b *sproutBlock, n, old int) int {
	w := p.w
	k := w &^ 3
	if old*w&3 == 0 {
		k = w
	}
	p.lo -= old * k
	p.hi += 1 + old*(w-k)
	p.terms -= old * w
	head, tail := p.lo, p.hi-1
	for row := 0; row < old; row++ {
		at := row * w
		copy(p.ids[at:at+k], p.buf[head:head+k])
		head += k
		for j := k; j < w; j++ {
			tail--
			p.ids[at+j] = p.buf[tail]
		}
	}
	i := 0
	for i < n && old+i < 4 && int(b.cursor[i]) == w {
		at := (old + i) * w
		copy(p.ids[at:at+8], b.row[i][:8])
		i++
	}
	p.n = old + i
	if !p.finish() {
		return -1
	}
	// Every non-final block contains 32 rows. A line can consume at
	// most three of them, so another group will supersede this one.
	return i
}

// Resolve the one potentially open group. Return the index of the first
// untouched input row. The prior group needs no work on a width change.
func (p *threadWriter) bridge(b *sproutBlock, n int) int {
	old := p.n
	p.n = 0
	if int(b.cursor[0]) != p.w {
		return 0
	}
	if p.repeat || old == 1 {
		if p.sameLast(&b.row[0]) {
			return p.extendCopy(b, n, old)
		}
		if p.repeat {
			return 0
		}
	}
	return p.extendLine(b, n, old)
}

func (p *threadWriter) fastBlock(b *sproutBlock, n int, final bool) int {
	i := 0
	if p.n != 0 {
		i = p.bridge(b, n)
		if i < 0 {
			return threadShort
		}
		if i == n {
			return threadOK
		}
	}
	head, trail, raw := b.reedEmitRange(p.buf[p.lo:p.hi], i, n-i)
	if head == reedLong {
		return threadUnsigned
	}
	if head < 0 {
		return threadShort
	}
	p.lo += head
	p.hi -= trail
	p.terms += raw
	if !final && b.cursor[n-1] <= 8 {
		// reedEmitRange returns the last group's signed count in
		// the otherwise unused mask for logical ID 255.
		last := int(int32(b.mask[255]))
		if last != 4 {
			p.w = int(b.cursor[n-1])
			p.repeat = last < 0
			if p.repeat {
				last = -last
			}
			p.n = last
		}
	}
	return threadOK
}

func (p *threadWriter) fastWrite(b *sproutBlock, a []int8, m int, r *arbor.Recipe) int {
	last := 128 + r.Count()
	for i := 0; i < m; i += 32 {
		n := min(32, m-i)
		// A shifted 4096-byte equality proves all 32 rows are copies
		// of the already validated preceding row. The 16-row gate is
		// a heuristic to avoid a second input read on ordinary blocks.
		if p.repeat && p.n >= 16 && p.n <= 255-32 && n == 32 &&
			*(*[4096]int8)(a[128*(i-1):]) == *(*[4096]int8)(a[128*i:]) {
			p.n += 32
			p.terms += 32 * p.w
			p.buf[p.hi+(p.w&3)] = byte(p.n)
			if p.n == 255 {
				p.n = 0
			}
			continue
		}
		if !b.sproutBuild(a[128*i:], n, SproutSized, r) {
			return threadInvalid
		}
		b.reedScatter(last)
		if status := p.fastBlock(b, n, i+n == m); status != threadOK {
			return status
		}
	}
	return threadOK
}
