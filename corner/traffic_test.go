package corner

import (
	"math/rand/v2"
	"testing"
)

// Project onto each pair of owners. Each stream has at most one
// unprocessed last event; there are no shared timestamps or buckets.
func perPair(events []change, m, n int, word bool) (out Traffic) {
	for i := range m {
		for j := range n {
			last := -1
			var x [2]prefix
			for _, e := range events {
				side := 0
				if e.owner == 2+m+j {
					side = 1
				} else if e.owner != 2+i {
					continue
				}
				if last >= 0 && last != side && (x[0].value != 0 || x[1].value != 0) {
					out.Switches++
					if x[0] != (prefix{}) && x[1] != (prefix{}) {
						out.Visits++
					}
				}
				if word {
					e.prefix = prefix{int64(uint32(e.value)), int64(uint32(e.moment))}
				}
				x[side], last = e.prefix, side
			}
		}
	}
	return
}

func TestTraffic(t *testing.T) {
	r := rand.New(rand.NewPCG(3576, 1294))
	choices := []int64{0, 0, 1, -1, 1 << 32, -1 << 32, 1<<32 + 7}
	differences := 0
	for trial := range 1200 {
		m, n := 1+r.IntN(10), 1+r.IntN(11)
		ev := make([]change, r.IntN(160))
		for i := range ev {
			id := 2 + r.IntN(m)
			if r.IntN(2) == 0 {
				id = 2 + m + r.IntN(n)
			}
			ev[i] = change{prefix{choices[r.IntN(len(choices))], choices[r.IntN(len(choices))]}, id}
		}
		sw := SwitchPlan{m: m, n: n, k: 100, events: ev}
		want := perPair(ev, m, n, false)
		if got := sw.Traffic(); got != want || sw.Visits() != want.Visits {
			t.Fatal(trial, got, want)
		}
		wantWord := perPair(ev, m, n, true)
		if wantWord.Visits != want.Visits {
			differences++
		}
		folded, lists := foldChanges(ev, m, n)
		p := WordSwitchPlan{m: m, k: 100, n: n, lists: lists}
		for _, e := range folded {
			p.events = append(p.events, wordChange{e.owner, uint32(e.value), uint32(e.moment)})
		}
		if got := p.Visits(); got != wantWord.Visits {
			t.Fatal(trial, got, wantWord)
		}
	}
	if differences == 0 {
		t.Fatal("missed cancellation on narrowing")
	}
}

func TestTrafficLarge(t *testing.T) {
	// Just four same-side runs, over 2^32 switches. An m*n table of
	// int64 would need 32 GiB, the independent answer is closed form.
	const q = 65536
	ev := make([]change, 4*q)
	for i := range 2 * q {
		ev[i] = change{prefix{1, 1}, 2 + i}
		ev[2*q+i] = change{prefix{0, 1}, 2 + i}
	}
	p := SwitchPlan{m: q, k: 1, n: q, events: ev}
	if got := p.Traffic(); got != (Traffic{3 * uint64(q) * q, 2 * uint64(q) * q}) {
		t.Fatal(got)
	}
}
