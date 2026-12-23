package corner

import (
	"errors"
	"unsafe"
)

// ErrWordRange means that the mixed output cannot be certified to lie
// in a common interval of width less than 2^32. PrepareSwitches may
// still apply and makes no such assumption.
var ErrWordRange = errors.New("corner: cannot certify a one-word mixed result")

const wordLimit = uint64(1) << 32

type peak struct{ positive, negative uint64 }

func (p *peak) add(x int64) {
	if x >= 0 {
		p.positive = max(p.positive, uint64(x))
	} else {
		p.negative = max(p.negative, uint64(-x))
	}
}

func capped(x, y uint64) uint64 {
	if x == 0 || y == 0 {
		return 0
	}
	if x >= wordLimit || y >= wordLimit {
		return wordLimit
	}
	return min(wordLimit, x*y)
}

// The vertical differences of A have levels in [-x.negative,x.positive],
// and analogously for the horizontal differences of B. A single bound
// for their dot products also covers cells with no support.
func wordInterval(x, y peak, k int) (uint64, uint64) {
	lo := max(capped(x.negative, y.positive), capped(x.positive, y.negative))
	hi := max(capped(x.positive, y.positive), capped(x.negative, y.negative))
	return capped(lo, uint64(k)), capped(hi, uint64(k))
}

// Per sign, bound the total area of any one signal, not the area
// under the envelope of all signals. The latter can be much larger.
func areas(entries []Entry, k int) peak {
	var bound peak
	for len(entries) > 0 {
		var value int64
		var mass peak
		owner := entries[0].Row
		for len(entries) > 0 && entries[0].Row == owner {
			e := entries[0]
			entries = entries[1:]
			end := int32(k)
			if len(entries) > 0 && entries[0].Row == owner {
				end = entries[0].Col
			}
			value += e.Value
			d := uint64(end - e.Col)
			if value > 0 {
				mass.positive = min(wordLimit, mass.positive+capped(uint64(value), d))
			} else {
				mass.negative = min(wordLimit, mass.negative+capped(uint64(-value), d))
			}
		}
		bound.positive = max(bound.positive, mass.positive)
		bound.negative = max(bound.negative, mass.negative)
	}
	return bound
}

// Use the tighter bound in each direction. The peak-only test costs
// no additional sort. Sparse signals can pass even when their large
// early moments wrap many times modulo 2^32.
func checkedBias(a, b *Matrix, x, y peak) (uint32, bool) {
	lo, hi := wordInterval(x, y, a.n)
	if lo+hi >= wordLimit {
		u, v := areas(a.data, a.n), areas(timeOrder(b.data, b.n), a.n)
		return areaBias(lo, hi, x, y, u, v)
	}
	return uint32(lo), true
}

// Row and column summaries can be prepared separately. Preserve the
// peak-only interval when it already suffices, including its bias.
func areaBias(lo, hi uint64, x, y, u, v peak) (uint32, bool) {
	lo = min(lo, capped(u.negative, y.positive)+capped(u.positive, y.negative),
		capped(v.negative, x.positive)+capped(v.positive, x.negative))
	hi = min(hi, capped(u.positive, y.positive)+capped(u.negative, y.negative),
		capped(v.positive, x.positive)+capped(v.negative, x.negative))
	return uint32(lo), lo+hi < wordLimit
}

type wordChange struct {
	owner         int
	value, moment uint32
}

// WordSwitchPlan computes Z modulo 2^32 before lifting each entry and
// reconstructing AB modulo 2^64. Neither AB nor the running products
// and moments have to fit in 32 bits.
type WordSwitchPlan struct {
	m, k, n int
	bias    uint32
	lists   int
	events  []wordChange
}

// WordSlot is scratch for one row, column or sentinel of WordSwitchPlan.
type WordSlot struct {
	value, moment uint32
	at, offset    int
	prev, next    [2]int
}

// PrepareWordSwitches applies the ordinary range check for the final
// product plus a one-word certificate for the mixed differences only.
func PrepareWordSwitches(a, b *Matrix) (*WordSwitchPlan, error) {
	wide, err := PrepareSwitches(a, b)
	if err != nil {
		return nil, err
	}
	p := &WordSwitchPlan{m: wide.m, k: wide.k, n: wide.n}
	var x, y peak
	for i := range wide.events {
		s := &wide.events[i]
		if s.owner < p.m+2 {
			x.add(s.value)
		} else {
			y.add(s.value)
		}
	}
	bias, ok := checkedBias(a, b, x, y)
	if !ok {
		return nil, ErrWordRange
	}
	p.bias = bias
	events, lists := foldChanges(wide.events, p.m, p.n)
	p.lists = lists
	p.events = make([]wordChange, len(events))
	for i := range events {
		s := &events[i]
		p.events[i] = wordChange{s.owner, uint32(s.value), uint32(s.moment)}
	}
	return p, nil
}

// Within a maximal run of events from one side the opposite prefixes
// cannot change. For each owner only the state entering the run and
// the last state leaving it matter. Keep that last state in the slot
// of its first occurrence. The temporary wide plan is private here.
// If no owner ever queries with zero value but nonzero moment, the
// live list will never be inspected and need not be maintained.
func foldChanges(events []change, m, n int) ([]change, int) {
	if len(events) == 0 {
		return nil, 0
	}
	last := make([]int, m+n+2)
	out := events[:0]
	first := 0
	lists := 1
	left := events[0].owner < m+2
	for i := range events {
		e := events[i]
		if side := e.owner < m+2; side != left {
			left, first = side, len(out)
		}
		pos := last[e.owner]
		if pos > first {
			out[pos-1] = e
		} else {
			if pos > 0 && uint32(out[pos-1].value) == 0 && uint32(out[pos-1].moment) != 0 {
				lists = 2
			}
			out = append(out, e)
			last[e.owner] = len(out)
		}
	}
	return out, lists
}

// Changes reports the retained owner updates, including closing
// changes, after coalescing consecutive runs on the same side.
func (p *WordSwitchPlan) Changes() int { return len(p.events) }

// Dims reports the logical dimensions of A and B.
func (p *WordSwitchPlan) Dims() (m, k, n int) { return p.m, p.k, p.n }

// WorkLen returns the required number of WordSlots.
func (p *WordSwitchPlan) WorkLen() int {
	if len(p.events) == 0 {
		return 0
	}
	return p.m + p.n + 2
}

// WorkBytes counts per-call scratch, excluding the destination.
func (p *WordSwitchPlan) WorkBytes() int64 {
	return int64(p.WorkLen()) * int64(unsafe.Sizeof(WordSlot{}))
}

// Bytes counts the retained backing arrays, excluding scratch and output.
func (p *WordSwitchPlan) Bytes() int64 {
	return int64(cap(p.events)) * int64(unsafe.Sizeof(wordChange{}))
}

// Use the upper half of dst as a compact, contiguous array of residues.
// For N entries residue i occupies word N+i. Writing result i touches
// words 2i and 2i+1, both strictly before the next residue N+i+1.
// The view is 4-byte aligned even for odd N. No endianness assumption.
func upperWords(dst []int64) []uint32 {
	ptr := unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), uintptr(len(dst))*4)
	return unsafe.Slice((*uint32)(ptr), len(dst))
}

func lift(dst []int64, z []uint32, n int, bias uint32) {
	for base := 0; base < len(dst); base += n {
		var acc int64
		for j, v := range z[base : base+n] {
			acc += int64(v+bias) - int64(bias)
			x := acc
			if base != 0 {
				x += dst[base-n+j]
			}
			dst[base+j] = x
		}
	}
}

func wordMove(w []WordSlot, t, head, lists int, e *wordChange) {
	x := &w[e.owner]
	for side := all; side < lists; side++ {
		if x.value != 0 || side == all && x.moment != 0 {
			a, b := x.prev[side], x.next[side]
			w[a].next[side], w[b].prev[side] = b, a
		}
		if e.value != 0 || side == all && e.moment != 0 {
			b := w[head].next[side]
			x.prev[side], x.next[side] = head, b
			w[head].next[side], w[b].prev[side] = e.owner, e.owner
		}
	}
	x.value, x.moment, x.at = e.value, e.moment, t
}

type wordKernel int

const (
	wordSubtract wordKernel = iota
	wordAccumulate
	wordNative
	wordComplete
)

// Mul writes the exact signed 64-bit product. Scratch can be reused.
func (p *WordSwitchPlan) Mul(dst []int64, work []WordSlot) error {
	return p.multiply(dst, work, wordComplete)
}

func initWords(w []WordSlot, m, n int) {
	clear(w)
	w[1].prev, w[1].next = [2]int{1, 1}, [2]int{1, 1}
	for i := range m {
		w[2+i].offset = i * n
	}
	for j := range n {
		w[2+m+j].offset = j
	}
}

func (p *WordSwitchPlan) multiply(dst []int64, work []WordSlot, kernel wordKernel) error {
	if p == nil || !fits(len(dst), p.m, p.n) || len(work) < p.WorkLen() {
		return ErrShape
	}
	if len(p.events) == 0 {
		clear(dst)
		return nil
	}
	w := work[:p.WorkLen()]
	initWords(w, p.m, p.n)
	z := upperWords(dst)
	clear(z)
	for i := range p.events {
		e := &p.events[i]
		x := &w[e.owner]
		head := 0
		if e.owner >= p.m+2 {
			head = 1
		}
		if x.value|x.moment != 0 {
			list := all
			if x.value == 0 {
				list = live
			}
			base, v, h, at := x.offset, x.value, x.moment, x.at
			j := w[head^1].next[list]
			switch {
			case nativeVisits && kernel >= wordNative:
				if w[j].at > at {
					wordRun(&z[base], &w[0], j, list, at, v, -h)
				}
			case kernel == wordSubtract:
				for ; w[j].at > at; j = w[j].next[list] {
					y := &w[j]
					z[base+y.offset] += v*y.moment - h*y.value
				}
			default:
				neg := -h
				for ; w[j].at > at; j = w[j].next[list] {
					y := &w[j]
					pos := base + y.offset
					z[pos] = z[pos] + v*y.moment + neg*y.value
				}
			}
		}
		wordMove(w, i+1, head, p.lists, e)
	}
	if nativeVisits && kernel == wordComplete {
		liftRuns(dst, z, p.n, p.bias)
	} else {
		lift(dst, z, p.n, p.bias)
	}
	return nil
}
