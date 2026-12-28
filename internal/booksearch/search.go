// Package booksearch plans the four signed column dictionaries used by
// indexpanel.PackTritBook. Its input is a row-major ternary matrix with 128
// columns. No right-hand values, output data or timing data enter the search.
package booksearch

import (
	"encoding/binary"
	"errors"
	"math/bits"
)

const (
	width    = 128
	physical = 512
	maxSteps = 640
	logical  = width + maxSteps
	pairs    = width * (width - 1) / 2
)

// ErrInput means the supplied dimensions or ternary coefficients are invalid.
var ErrInput = errors.New("booksearch: expected 1..4096 rows of 128 ternary coefficients")

// Plan describes a BookBasis or BookTile stream. Size includes Program and
// the row body, which the receiver derives from A. No hints are required.
type Plan struct {
	Dual    bool
	Slots   int    // peak logical positions, including all 128 original columns
	Program []byte // physical, little-endian updates
	Terms   int    // remaining nonzero terms, including both signs
	Size    int
}

// Plans shares the search across two budgets (2 and 4 KiB) and two layouts.
// Dual plans keep both orientations in the right-hand table.
type Plans struct {
	Plain2, Plain4, PDual2, PDual4 Plan
	Nonzero                        int // number of nonzero entries before substitutions
	Zero                           int // number of all-zero input rows
}

// Search builds all four plans. For repeated calls reuse a Workspace.
func Search(a []int8, m int) (Plans, error) {
	var w Workspace
	return w.Search(a, m)
}

// The order of terms is their creation order. Physical slots may be recycled
// in a completely different order; a retired term always keeps count zero.
type term struct {
	count uint16
	slot  uint16
}

type chunk struct {
	set, neg uint64 // sign bits outside set are deliberately unspecified
}

type step struct {
	word uint32
	hits uint16
	peak uint16
}

// Workspace is reusable, including across matrix sizes. Its zero value is
// ready. A single Workspace must not be used concurrently. Returned programs
// are independent of the workspace.
type Workspace struct {
	data   []chunk
	heap   []uint32
	graph  *neighborhood
	stats  Stats
	terms  [logical]term
	steps  [maxSteps]step
	free   [physical / 64]uint64
	stride int
}

// Stats counts whole-column score evaluations in the preceding successful
// call. Each evaluation costs two popcounts for each block of 64 rows.
type Stats struct {
	Initial, Extensions, Rechecks int
	Steps, PeakHeap               int
}

// Stats returns the counts for comparing the screened and all-pairs runs.
func (w *Workspace) Stats() Stats { return w.stats }

// Search uses the same selection rule as the package function.
func (w *Workspace) Search(a []int8, m int) (Plans, error) {
	return w.SearchDistances(a, m, nil)
}

// SearchDistances optionally retains the initial LUT distances at index
// y*(y-1)/2+x for x<y. The distance is the size of the union of nonzero
// rows minus the larger of the equal-sign and opposite-sign match counts.
func (w *Workspace) SearchDistances(a []int8, m int, dist *[pairs]uint16) (Plans, error) {
	return w.search(a, m, dist, true, physical)
}

// Search2 only fills Plain2 and PDual2. It stops when the best next merge
// needs a slot beyond the 2 KiB plain budget. Distances and input counts
// have the same meaning as in SearchDistances.
func (w *Workspace) Search2(a []int8, m int, dist *[pairs]uint16) (Plans, error) {
	return w.search(a, m, dist, true, 256)
}

// SearchAll is an exact control. Each newly created term is scored against
// every other term with at least three remaining occurrences.
func (w *Workspace) SearchAll(a []int8, m int, dist *[pairs]uint16) (Plans, error) {
	return w.search(a, m, dist, false, physical)
}

func (w *Workspace) search(a []int8, m int, dist *[pairs]uint16, screen bool, limit int) (Plans, error) {
	if m < 1 || m > 4096 || len(a) != width*m {
		return Plans{}, ErrInput
	}
	var p Plans
	w.stats = Stats{}
	w.stride = (m + 63) / 64
	n := limit * w.stride
	if cap(w.data) < n {
		w.data = make([]chunk, n)
	} else {
		w.data = w.data[:n]
		clear(w.data[:width*w.stride])
	}
	for j := range width {
		w.terms[j] = term{slot: uint16(j)}
	}
	for i := range m {
		bit := uint64(1) << uint(i&63)
		prev := p.Nonzero
		for j, v := range a[i*width : (i+1)*width] {
			if v == 0 {
				continue
			}
			if v != 1 && v != -1 {
				return Plans{}, ErrInput
			}
			q := &w.data[j*w.stride+i/64]
			q.set |= bit
			q.neg |= uint64(v>>1) & bit
			w.terms[j].count++
			p.Nonzero++
		}
		if p.Nonzero == prev {
			p.Zero++
		}
	}
	for j := range w.free {
		w.free[j] = ^uint64(0)
	}
	for j := range width {
		if w.terms[j].count != 0 {
			w.free[j/64] &^= 1 << uint(j&63)
		}
	}
	w.heap = w.heap[:0]
	var g *neighborhood
	if screen {
		if w.graph == nil {
			w.graph = new(neighborhood)
		} else {
			clear(w.graph[:width])
		}
		g = w.graph
	}
	for y := 1; y < width; y++ {
		w.pairsWith(y, dist, true, g)
	}
	w.stats.Initial, w.stats.Extensions = w.stats.Extensions, 0
	w.stats.PeakHeap = len(w.heap)
	for i := len(w.heap)/2 - 1; i >= 0; i-- {
		w.down(i, w.heap[i])
	}
	trace := w.discover(g, limit)
	w.stats.Steps = len(trace)
	p.Plain2 = choose(trace, m, p.Nonzero, 256, false)
	p.PDual2 = choose(trace, m, p.Nonzero, 128, true)
	if limit == physical {
		p.Plain4 = choose(trace, m, p.Nonzero, 512, false)
		p.PDual4 = choose(trace, m, p.Nonzero, 256, true)
	}
	return p, nil
}

func (w *Workspace) column(slot uint16) []chunk {
	start := int(slot) * w.stride
	return w.data[start : start+w.stride]
}

// One pair key represents both signs. Common rows split into two disjoint
// sets; consuming the winner leaves the other sign available.
func scores(a, b []chunk) (plus, minus int) {
	b = b[:len(a)]
	for i, x := range a {
		y := b[i]
		common := x.set & y.set
		other := common & (x.neg ^ y.neg)
		plus += bits.OnesCount64(common ^ other)
		minus += bits.OnesCount64(other)
	}
	return
}

func (w *Workspace) pairsWith(y int, dist *[pairs]uint16, initial bool, g *neighborhood) {
	r := w.terms[y]
	if r.count < 3 && dist == nil {
		return
	}
	b := w.column(r.slot)
	for x := 0; x < y; x++ {
		l := w.terms[x]
		if l.count < 3 && dist == nil {
			continue
		}
		s, t := scores(w.column(l.slot), b)
		w.stats.Extensions++
		f := max(s, t)
		if dist != nil {
			dist[y*(y-1)/2+x] = uint16(int(l.count) + int(r.count) - s - t - f)
		}
		if f < 3 {
			continue
		}
		if g != nil {
			g.link(x, y, s, t)
		}
		w.insert(key(x, y, f), initial)
	}
}

// take writes a new column only after both old columns have been read. The
// destination may equal either source. The new sign is the sign of x.
func take(x, y, z []chunk, minus bool) {
	y = y[:len(x)]
	z = z[:len(x)]
	flips := ^uint64(0)
	if minus {
		flips = 0
	}
	for j, a := range x {
		b := y[j]
		used := a.set & b.set & (a.neg ^ b.neg ^ flips)
		x[j].set = a.set ^ used
		y[j].set = b.set ^ used
		z[j] = chunk{used, a.neg}
	}
}

func (w *Workspace) discover(g *neighborhood, limit int) []step {
	peak := width
	n := 0
	for len(w.heap) > 0 && n < maxSteps {
		head := w.heap[0]
		x, y := int(^head>>10&1023), int(^head&1023)
		left, right := &w.terms[x], &w.terms[y]
		if left.count < 3 || right.count < 3 {
			w.remove()
			continue
		}
		a, b := w.column(left.slot), w.column(right.slot)
		s, t := scores(a, b)
		w.stats.Rechecks++
		f := max(s, t)
		if f < 3 {
			w.remove()
			continue
		}
		if f != int(head>>20)+3 {
			// The original pair can only lose rows. Restore a tighter upper
			// bound; its relative order with other stale pairs may change.
			w.down(0, key(x, y, f))
			continue
		}
		left.count -= uint16(f)
		right.count -= uint16(f)
		if left.count == 0 {
			w.free[left.slot/64] |= 1 << (left.slot & 63)
		}
		if right.count == 0 {
			w.free[right.slot/64] |= 1 << (right.slot & 63)
		}
		var dest int
		for dest < limit && w.free[dest/64] == 0 {
			dest += 64
		}
		if dest == limit {
			break
		}
		dest += bits.TrailingZeros64(w.free[dest/64])
		w.free[dest/64] &^= 1 << uint(dest&63)
		peak = max(peak, dest+1)
		op := uint32(left.slot) | uint32(right.slot)<<9 | uint32(dest)<<23
		if t > s {
			op |= 1 << 19
		}
		w.steps[n] = step{op, uint16(f), uint16(peak)}
		n++
		if n == maxSteps {
			break
		}
		take(a, b, w.column(uint16(dest)), t > s)
		if other := min(s, t); other >= 3 {
			w.down(0, key(x, y, other))
		} else {
			w.remove()
		}
		pos := width + n - 1
		w.terms[pos] = term{uint16(f), uint16(dest)}
		if g == nil {
			w.pairsWith(pos, nil, false, nil)
		} else {
			w.screened(g, x, y, pos, t > s)
		}
		w.stats.PeakHeap = max(w.stats.PeakHeap, len(w.heap))
	}
	return w.steps[:n]
}

// Keep the longest equally good prefix, including a tie with the empty one.
// A later prefix may recover after the fixed fee or the next group of eight.
func choose(trace []step, m, nnz, limit int, dual bool) Plan {
	tags, overhead := 2, 10
	if dual {
		tags, overhead = 1, 11
	}
	p := Plan{Dual: dual, Slots: width, Terms: nnz}
	best, hits, d := 0, 0, 0
	for i, e := range trace {
		if int(e.peak) > limit {
			break
		}
		j := i + 1
		hits += int(e.hits)
		gain := 4*hits - 11*j - 2*((j+7)/8) - overhead
		if gain >= best {
			d, best = j, gain
			p.Slots, p.Terms = int(e.peak), nnz-hits
		}
	}
	p.Size = 4*d + tags*m + 2*p.Terms
	p.Program = make([]byte, 4*d)
	for i, e := range trace[:d] {
		v := e.word
		if dual {
			// (x,y,sub,z) -> (2x,2y+sub,0,2z).
			v = (v&^(1<<19))<<1 | (v>>19&1)<<9
		}
		binary.LittleEndian.PutUint32(p.Program[4*i:], v)
	}
	return p
}
