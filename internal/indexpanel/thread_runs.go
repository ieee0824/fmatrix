//go:build !armprobe || (threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"bytes"

	"fmatrix/internal/arbor"
)

type threadMode byte

const (
	threadSerial threadMode = iota
	threadBridge
	threadGap
	threadProtect
	threadPair
)

// PackThreadGap keeps the two ends of the allocation in place. A spare
// signed jump slot follows the final row if there is unused space.
func PackThreadGap(a []int8, m, k int, r *arbor.Recipe, hint int) (*Ribbon, error) {
	return packThreadMode(a, m, k, r, hint, threadGap)
}

// PackThreadProtect does not split a pair of equal rows to fill a line.
// It has a 61/49 bound relative to the best RibbonCross scan.
func PackThreadProtect(a []int8, m, k int, r *arbor.Recipe, hint int) (*Ribbon, error) {
	return packThreadMode(a, m, k, r, hint, threadProtect)
}

// PackThreadPair keeps just one exception for a short pair after a
// singleton. The worst scan ratio is 55/49. See docs/RIBBON_RATIO.md.
func PackThreadPair(a []int8, m, k int, r *arbor.Recipe, hint int) (*Ribbon, error) {
	return packThreadMode(a, m, k, r, hint, threadPair)
}

// p holds up to three rows not yet written. Capturing a run first keeps
// p from consuming only its first few rows. A full repeat of 255 always
// leaves p empty, so the same decision can be made on a short remainder.
type threadRun struct {
	ids  [8]byte
	w, n int
}

func (s *threadRun) emit(p *threadWriter, pair bool) bool {
	w, n := s.w, s.n
	s.n = 0
	if p.n != 0 && p.w != w && !p.finish() {
		return false
	}
	p.w = w
	if n == 1 || pair && w <= 2 && n == 2 && p.n == 1 {
		for range n {
			copy(p.ids[p.n*w:], s.ids[:w])
			p.n++
		}
		p.repeat = false
		return p.n != 4 || p.finish()
	}
	if p.n != 0 && !p.finish() {
		return false
	}
	p.n, p.repeat = n, true
	copy(p.ids[:], s.ids[:w])
	return p.finish()
}

func (p *threadWriter) runs(b *sproutBlock, a []int8, m int, r *arbor.Recipe, pair bool) int {
	var s threadRun
	last := 128 + r.Count()
	for i := 0; i < m; i += 32 {
		n := min(32, m-i)
		if !b.sproutBuild(a[128*i:], n, SproutSized, r) {
			return threadInvalid
		}
		b.reedScatter(last)
		for j := range n {
			w := int(b.cursor[j])
			v := &b.row[j]
			if s.n != 0 && (w != s.w || !bytes.Equal(v[:w], s.ids[:w])) && !s.emit(p, pair) {
				return threadShort
			}
			if w > 8 {
				if w >= 128 {
					return threadUnsigned
				}
				if p.n != 0 && !p.finish() {
					return threadShort
				}
				if p.hi-p.lo <= w {
					return threadShort
				}
				p.terms += w
				p.hi--
				p.buf[p.hi] = byte(w)
				end := w &^ 3
				p.lo += copy(p.buf[p.lo:], v[:end])
				for _, x := range v[end:w] {
					p.hi--
					p.buf[p.hi] = x
				}
				continue
			}
			if s.n == 0 {
				s.w = w
				copy(s.ids[:], v[:8])
			}
			s.n++
			if s.n == 255 && !s.emit(p, pair) {
				return threadShort
			}
		}
	}
	if s.n != 0 && !s.emit(p, pair) || p.n != 0 && !p.finish() {
		return threadShort
	}
	return threadOK
}
