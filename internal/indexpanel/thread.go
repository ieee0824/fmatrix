//go:build !armprobe || (threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import "fmatrix/internal/arbor"

// Pending rows all have the same width. After two equal rows the first
// row alone represents the run, even when it spans several input blocks.
// After two unequal rows equality is irrelevant until the next group.
type threadWriter struct {
	buf    []byte
	lo, hi int
	terms  int
	w, n   int
	repeat bool
	ids    [32]byte
}

// Finish one pending group. Greedy accepts a line for every n>=2 and
// for a singleton exactly when w>=4. A copy always takes priority.
func (p *threadWriter) finish() bool {
	w, n := p.w, p.n
	lo, hi := p.lo, p.hi
	p.terms += n * w
	p.n = 0
	if p.repeat {
		if hi-lo < w+2 {
			return false
		}
		hi--
		p.buf[hi] = byte(-34 - w)
		hi--
		p.buf[hi] = byte(n)
		n = 1
	} else {
		if hi-lo <= w*n {
			return false
		}
		hi--
		switch {
		case n == 1 && w < 4:
			p.buf[hi] = byte(w)
		case w&3 != 0 && w*n&3 == 0:
			p.buf[hi] = byte(-43 - 2*(w-1) - (n/2 - 1))
			p.lo = lo + copy(p.buf[lo:], p.ids[:n*w])
			p.hi = hi
			return true
		default:
			p.buf[hi] = byte(-2 - 4*(w-1) - (n - 1))
		}
	}
	switch {
	case w&3 == 0:
		lo += copy(p.buf[lo:], p.ids[:n*w])
	case w < 4:
		for _, x := range p.ids[:n*w] {
			hi--
			p.buf[hi] = x
		}
	default:
		for j := 0; j < n*w; j += w {
			copy(p.buf[lo:lo+4], p.ids[j:j+4])
			lo += 4
			for _, x := range p.ids[j+4 : j+w] {
				hi--
				p.buf[hi] = x
			}
		}
	}
	p.lo, p.hi = lo, hi
	return true
}

const (
	threadOK = iota
	threadShort
	threadUnsigned
	threadInvalid
)

func (p *threadWriter) put(b *sproutBlock, n int) int {
	for i := range n {
		w := int(b.cursor[i])
		v := &b.row[i]
		if w > 8 {
			if w >= 128 {
				return threadUnsigned
			}
			if p.n != 0 && !p.finish() {
				return threadShort
			}
			lo, hi := p.lo, p.hi
			if hi-lo <= w {
				return threadShort
			}
			hi--
			p.buf[hi] = byte(w)
			k := w &^ 3
			p.lo = lo + copy(p.buf[lo:], v[:k])
			for _, x := range v[k:w] {
				hi--
				p.buf[hi] = x
			}
			p.hi = hi
			p.terms += w
			continue
		}
		if p.n != 0 {
			if w == p.w {
				if p.n == 1 || p.repeat {
					j := 0
					for j < w && v[j] == p.ids[j] {
						j++
					}
					if j == w {
						p.repeat = true
						p.n++
						if p.n == 255 && !p.finish() {
							return threadShort
						}
						continue
					}
				}
				if !p.repeat {
					// The last write starts at most at offset 3*8.
					// Only the first w bytes of each write are live.
					off := w * p.n
					copy(p.ids[off:off+8], v[:8])
					p.n++
					if p.n == 4 && !p.finish() {
						return threadShort
					}
					continue
				}
			}
			if !p.finish() {
				return threadShort
			}
		}
		p.w, p.n, p.repeat = w, 1, false
		copy(p.ids[:8], v[:8])
	}
	return threadOK
}

func (p *threadWriter) write(b *sproutBlock, a []int8, m int, r *arbor.Recipe) int {
	last := 128 + r.Count()
	for i := 0; i < m; i += 32 {
		n := min(32, m-i)
		if !b.sproutBuild(a[128*i:], n, SproutSized, r) {
			return threadInvalid
		}
		b.reedScatter(last)
		if status := p.put(b, n); status != threadOK {
			return status
		}
	}
	if p.n != 0 && !p.finish() {
		return threadShort
	}
	return threadOK
}

// PackThread produces exactly PackRibbon's RibbonGreedy byte stream.
// hint is the number of positive IDs before greedy grouping. It is only
// a reservation: no input row is trusted or omitted on the strength of it.
// The returned plan may retain up to start+m+terms bytes of backing store.
func PackThread(a []int8, m, k int, r *arbor.Recipe, hint int) (*Ribbon, error) {
	return packThread(a, m, k, r, hint, false)
}

// Compact the tail once, after every source row has been validated.
// The two ranges may overlap, including when there is only one free byte.
func (p *threadWriter) seal(start, m, reserve int) []byte {
	if p.lo == p.hi {
		return p.buf
	}
	data := p.buf
	if reserve > m+p.terms {
		// Keep an oversized guess out of the returned allocation.
		data = make([]byte, p.lo+len(p.buf)-p.hi)
		copy(data[start:p.lo], p.buf[start:p.lo])
	}
	used := p.lo + copy(data[p.lo:], p.buf[p.hi:])
	return data[:used]
}

// A 32-row block with v nonempty rows and t IDs needs at most
// v+t bytes for nonempty groups and 2(v+1) bytes for runs of zeros.
// A global zero run uses no more than two bytes per 32-row piece.
// A 128-ID unsigned row is impossible after the first pair or with
// fewer than 128 total IDs.
func threadReserve(m, terms, pairs int) int {
	if pairs != 0 || terms < 128 {
		return min(m+terms, 4*terms+2*((m+31)/32))
	}
	return m + terms
}

func packThread(a []int8, m, k int, r *arbor.Recipe, hint int, fast bool) (*Ribbon, error) {
	if fast {
		return packThreadMode(a, m, k, r, hint, threadBridge)
	}
	return packThreadMode(a, m, k, r, hint, threadSerial)
}

func packThreadMode(a []int8, m, k int, r *arbor.Recipe, hint int, mode threadMode) (*Ribbon, error) {
	if m <= 0 || k != 128 || m > len(a)/128 || len(a) != m*128 ||
		m > (int(^uint(0)>>1)-512)/700 || !r.Valid(128, arbor.Center) {
		return nil, ErrShape
	}
	var b sproutBlock
	pairs := 2 * r.Count()
	start := (17 + pairs + 3) &^ 3
	count := hint < 0 || hint > 128*m
	for {
		var reserve int
		if count {
			var ok bool
			reserve, _, ok = b.transform(a, m, SproutTwice, r, nil)
			if !ok {
				return nil, ErrShape
			}
		} else {
			reserve = threadReserve(m, hint, pairs)
		}
		p := threadWriter{buf: make([]byte, start+reserve), lo: start, hi: start + reserve}
		var status int
		switch mode {
		case threadSerial:
			status = p.write(&b, a, m, r)
		case threadBridge, threadGap:
			status = p.fastWrite(&b, a, m, r)
		default:
			status = p.runs(&b, a, m, r, mode == threadPair)
		}
		switch status {
		case threadUnsigned:
			// 128 is legal only in the unsigned format. Validate the
			// entire input, including blocks after the first such row.
			q, err := PackSprout(a, m, k, SproutSized, r, reserve-m)
			if err != nil {
				return nil, err
			}
			return &Ribbon{*q, false}, nil
		case threadInvalid:
			return nil, ErrShape
		case threadShort:
			if count {
				return nil, ErrShape
			}
			count = true
			continue
		}
		var data []byte
		if mode == threadGap && p.lo < p.hi && reserve <= m+p.terms {
			// Repaired group boundaries may have left obsolete IDs.
			clear(p.buf[p.lo : p.hi-1])
			p.buf[p.hi-1] = ribStop
			data = p.buf
		} else {
			data = p.seal(start, m, reserve)
		}
		data[0] = r[0]
		copy(data[1:1+pairs], r[arbor.Header:])
		copy(data[1+pairs:17+pairs], r[2:18])
		return &Ribbon{Quads{data, m, start, QuadsJump}, true}, nil
	}
}
