package factorgrid

import "slices"

// end[l*K+b] is the largest h for which [l,h) costs at most b
// above its mandatory pairs. first witnesses a cut before zero-cost
// closure. It is used only for irreducible intervals at minimum budget.
type excessFront struct {
	d, K       int
	end, first []int
	updates    int
}

func (a excessFront) row(l int) []int     { return a.end[l*a.K : (l+1)*a.K] }
func (a excessFront) budget(l, h int) int { b, _ := slices.BinarySearch(a.row(l), h); return b }

func excessFrontiers(p pairHistories, K int) excessFront {
	d := p.d
	a := excessFront{d: d, K: K, end: make([]int, d*K), first: make([]int, d*K)}
	if d == 0 {
		return a
	}
	for i := range a.row(d - 1) {
		a.row(d - 1)[i] = d
	}
	if d == 1 {
		return a
	}
	events := p.schedule()
	work := newExcessScratch(p, K)
	q := newThresholdTree(d, K)
	stamps := make([]int, len(p.groups))
	for l := d - 2; l >= 0; l-- {
		q.activate(l+1, a.row(l+1))
		for link := events.head[l]; link != 0; {
			e := events.events[link-1]
			link = e.next
			id := e.id
			if stamps[id] < 0 || stamps[id] == l+1 {
				continue
			}
			stamps[id] = l + 1
			v := p.groups[id]
			if work.limits(p, v, l) {
				stamps[id] = -1
			}
			q.setPair(v.i+1, v.j, id+1, work.limit)
			a.updates++
		}
		// Past the maximum offered by smaller left budgets, the left
		// child must use all b units. Every further extension is free.
		row := a.row(l)
		for b := range row {
			row[b] = l + 1
		}
		for b := 0; b < K; b++ {
			row[b] = q.close(row[b])
			if row[b] == d {
				for c := b + 1; c < K; c++ {
					row[c] = d
				}
				break
			}
			if b+1 < K {
				next := q.prefix(row[b])
				for t := 1; b+t < K; t++ {
					if next[t].end > row[b+t] {
						row[b+t] = next[t].end
						a.first[l*K+b+t] = next[t].cut
					}
				}
			}
		}
	}
	return a
}
