package main

import (
	"container/heap"
	"fmt"
	"unicode/utf8"
)

// These are limits of the standalone checker, not of the theorem.
const (
	maxEvents = 4096
	maxWeight = 65536
)

// A rune first defines a value, and every later occurrence reads it.
// Indices in owner are definition times. The replay does not use them.
type trace struct {
	events            []rune
	owner, prev, next []int
	values, peak      int
}

func parseTrace(sequence string) (*trace, error) {
	n := utf8.RuneCountInString(sequence)
	if n < 2 || n > maxEvents || !utf8.ValidString(sequence) {
		return nil, fmt.Errorf("expected 2..%d valid UTF-8 events", maxEvents)
	}
	t := &trace{
		events: []rune(sequence),
		owner:  make([]int, n),
		prev:   make([]int, n),
		next:   make([]int, n),
	}
	last := make(map[rune]int)
	for i, x := range t.events {
		t.owner[i], t.prev[i], t.next[i] = i, -1, -1
		if j, ok := last[x]; ok {
			t.owner[i], t.prev[i], t.next[j] = t.owner[j], j, i
		}
		last[x] = i
	}
	t.values = len(last)
	live := 0
	for i, x := range t.events {
		if t.prev[i] < 0 {
			if t.next[i] < 0 {
				return nil, fmt.Errorf("unused definition %q at event %d", x, i)
			}
			live++
		} else if t.next[i] < 0 {
			live--
		}
		t.peak = max(t.peak, live)
	}
	return t, nil
}

type prices struct{ forward, transpose int64 }

func (p prices) validate() error {
	if min(p.forward, p.transpose) < 0 || max(p.forward, p.transpose) > maxWeight ||
		p.forward+p.transpose == 0 {
		return fmt.Errorf("weights must be in 0..%d and not both zero", maxWeight)
	}
	return nil
}

func (p prices) charge(misses, runs int) int64 {
	return p.forward*int64(misses+runs) + 2*p.transpose*int64(misses)
}

// hot[i] protects the entire interval from i to next[i]. A non-hot
// interval may start in a free fast slot, but must leave it before use.
func (t *trace) counts(hot []bool) (misses, runs int) {
	for i, j := range t.next {
		if j >= 0 && !hot[i] {
			misses++
			if t.prev[i] < 0 || hot[t.prev[i]] {
				runs++
			}
		}
	}
	return misses, runs
}

// Keep the active intervals with the earliest ends. An incoming
// interval may itself lose the competition for a fast slot.
func (t *trace) greedy(fast int) []bool {
	hot := make([]bool, len(t.events))
	h := &endsHeap{next: t.next, pos: make([]int, len(t.events))}
	for i, j := range t.next {
		if p := t.prev[i]; p >= 0 && hot[p] {
			heap.Remove(h, h.pos[p])
		}
		if j >= 0 {
			hot[i] = true
			heap.Push(h, i)
			if h.Len() > fast {
				hot[heap.Pop(h).(int)] = false
			}
		}
	}
	return hot
}

type endsHeap struct{ starts, next, pos []int }

func (h *endsHeap) Len() int           { return len(h.starts) }
func (h *endsHeap) Less(i, j int) bool { return h.next[h.starts[i]] > h.next[h.starts[j]] }
func (h *endsHeap) Swap(i, j int) {
	h.starts[i], h.starts[j] = h.starts[j], h.starts[i]
	h.pos[h.starts[i]], h.pos[h.starts[j]] = i, j
}
func (h *endsHeap) Push(v any) {
	x := v.(int)
	h.pos[x] = len(h.starts)
	h.starts = append(h.starts, x)
}
func (h *endsHeap) Pop() any {
	i := len(h.starts) - 1
	x := h.starts[i]
	h.starts = h.starts[:i]
	return x
}
