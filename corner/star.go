package corner

import "unsafe"

// StarSlot holds the accumulator and one open right-hand interval per
// column. Its contents can be reused without initialization.
type StarSlot struct {
	sum, opened       int64
	chosen            int // one plus the last selected right interval, even when closed
	first, last, next int
}

// WorkLen returns the number of StarSlots required by Mul.
func (p *StarPlan) WorkLen() int {
	if len(p.left) == 0 {
		return 0
	}
	return p.n
}

// WorkBytes counts per-call storage, excluding the destination.
func (p *StarPlan) WorkBytes() int64 {
	return int64(p.WorkLen()) * int64(unsafe.Sizeof(StarSlot{}))
}

// A: close right stars that crossed the preceding left end p and
// finish by the current end b. A gap between p and a contributes zero.
func (p *StarPlan) finish(w []StarSlot, old, x *leftLevel) {
	nodes := p.index[closeRight]
	v := descending(old.to)
	for idx := old.head[closeRight]; idx != 0; {
		node := &nodes[idx]
		y := &p.right[node.item]
		if y.to > x.to {
			break
		}
		slot := &w[y.owner]
		if slot.chosen == node.item+1 {
			past := x.sum + int64(max(0, y.to-x.from))*x.value
			slot.sum += y.value * (past - slot.opened)
		}
		idx = node.then(v)
	}
}

// Find the first still-uncovered overlap of this interval in every
// relevant column. The scratch list avoids scanning n for each x.
func (p *StarPlan) candidates(w []StarSlot, x *leftLevel, previousStart int32) int {
	head := 0
	// C, D: the first and last nonzero intervals starting in [a,b).
	nodes := p.index[firstStart]
	v := descending(x.from)
	for idx := x.head[firstStart]; idx != 0; {
		node := &nodes[idx]
		y := &p.right[node.item]
		if y.from >= x.to {
			break
		}
		slot := &w[y.owner]
		slot.first, slot.next = node.item+1, head
		head = int(y.owner) + 1
		idx = node.then(v)
	}
	nodes = p.index[lastStart]
	v = ascending(x.to)
	for idx := x.head[lastStart]; idx != 0; {
		node := &nodes[idx]
		y := &p.right[node.item]
		if y.from < x.from {
			break
		}
		w[y.owner].last = node.item + 1
		idx = node.then(v)
	}
	// B: the interval crossing a takes precedence, unless it has
	// already been selected as a right-hand center. A start no
	// later than the previous left start was necessarily selected.
	nodes = p.index[crossStart]
	v = ascending(x.from)
	for idx := x.head[crossStart]; idx != 0; {
		node := &nodes[idx]
		y := &p.right[node.item]
		if y.from <= previousStart {
			break
		}
		slot := &w[y.owner]
		if slot.chosen != node.item+1 {
			if slot.first == 0 {
				slot.next, slot.last = head, node.item+1
				head = int(y.owner) + 1
			}
			slot.first = node.item + 1
		}
		idx = node.then(v)
	}
	return head
}

func (p *StarPlan) accumulate(w []StarSlot, src []leftLevel) int {
	var old *leftLevel
	start := int32(-1)
	count := 0
	for i := range src {
		x := &src[i]
		if old != nil {
			p.finish(w, old, x)
		}
		for id := p.candidates(w, x, start); id != 0; {
			slot := &w[id-1]
			y := &p.right[slot.first-1]
			t := max(x.from, y.from)
			if y.to <= x.to {
				// x survives at least as long as y. Integrate all
				// remaining right overlaps of x in one multiplication.
				tail := &p.right[slot.last-1]
				slot.sum += x.value * (tail.integral(x.to) - y.integral(t))
			} else {
				// Pick y. Its end will be reported by A or by the
				// final row pass, even if subsequent x's are skipped.
				slot.chosen = slot.first
				slot.opened = x.integral(t)
			}
			count++
			slot.first = 0
			id = slot.next
		}
		old, start = x, x.from
	}
	return count
}

// Mul overwrites dst with the exact row-major product.
func (p *StarPlan) Mul(dst []int64, work []StarSlot) error {
	_, err := p.MulWithRank(dst, work)
	return err
}

// MulWithRank additionally reports the sum of the real ranks of the
// interval-overlap matrices. This is the number of multiplications
// between left and right values. It saturates at MaxUint64.
func (p *StarPlan) MulWithRank(dst []int64, work []StarSlot) (uint64, error) {
	if p == nil || !fits(len(dst), p.m, p.n) || len(work) < p.WorkLen() {
		return 0, ErrShape
	}
	return p.run(dst, work[:p.WorkLen()], nil)
}

// Visit emits completed rows using one reusable row and WorkLen()
// scratch slots. The callback must not retain or modify the row.
func (p *StarPlan) Visit(row []int64, work []StarSlot, fn func(int, []int64) error) error {
	if p == nil || p.m <= 0 || fn == nil || len(row) < p.n || len(work) < p.WorkLen() {
		return ErrShape
	}
	_, err := p.run(row[:p.n:p.n], work[:p.WorkLen()], fn)
	return err
}

func (p *StarPlan) run(dst []int64, w []StarSlot, fn func(int, []int64) error) (uint64, error) {
	var rank uint64
	var prev []int64
	left := p.left
	for i := range p.m {
		n := 0
		for n < len(left) && int(left[n].owner) == i {
			n++
		}
		row := dst[:p.n:p.n]
		if n == 0 {
			if prev == nil {
				clear(row)
			} else {
				copy(row, prev)
			}
		} else {
			clear(w)
			rank = addCount(rank, p.accumulate(w, left[:n]))
			last := &left[n-1]
			total := last.integral(last.to)
			var s int64
			for j := range w {
				slot := &w[j]
				if slot.chosen != 0 {
					y := &p.right[slot.chosen-1]
					if y.to > last.to {
						slot.sum += y.value * (total - slot.opened)
					}
				}
				s += slot.sum
				val := s
				if prev != nil {
					val += prev[j]
				}
				row[j] = val
			}
			left = left[n:]
		}
		if fn != nil {
			if err := fn(i, row); err != nil {
				return 0, err
			}
		} else {
			dst = dst[p.n:]
		}
		prev = row
	}
	return rank, nil
}
