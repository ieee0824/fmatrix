package colpair

// Cost charges Batch for each complete group of Width records in a
// row, plus Item for each leftover record. All three must be positive.
// Use {Width:1, Batch:1, Item:1} to minimize storage alone.
type Cost struct {
	Width, Batch, Item uint16
}

// Fork describes replacing one full pair and the final singleton with
// (First, Center) and (Last, Center). Only one slot may carry Center's
// coefficient per row. Slot == -1 means there is no profitable change.
// Saved counts records removed. Reduction counts the saved cost units.
type Fork struct {
	Slot                int
	First, Center, Last int32
	Saved, Reduction    int64
}

// ForkDense returns a disjoint plan and the best single replacement
// relative to that plan. Each row uses a minimum number of records for
// the chosen triple. Reject an increase in total records, maximize cost
// reduction, then maximize records saved. Ties retain the earliest choice.
// Time is O(m*k) and scratch including row counts is O(m+k).
func ForkDense(src []int8, m, k int, order Order, c Cost) (Plan, Fork, error) {
	best := Fork{Slot: -1}
	if !valid(m, k, order) || len(src)/k != m || len(src)%k != 0 ||
		c.Width == 0 || c.Batch == 0 || c.Item == 0 {
		return Plan{}, best, ErrShape
	}
	span := min(k, scanWindow)
	a := matrix{data: src, m: m, k: k, span: span, scratch: make([]int, span), rowCounts: make([]int32, m)}
	p := a.plan(order)
	if p.Active < 3 || p.Active%2 == 0 || p.Records == p.RowBound {
		return p, best, nil
	}
	n := len(p.Pairs) - 1
	u := p.Pairs[n].First
	for i, t := range p.Pairs[:n] {
		first, last := t.First, t.Second
		var ca, cb, cc, da, db, dc int64
		for j, count := range a.rowCounts {
			r := src[j*k : (j+1)*k]
			x, y, z := r[first] != 0, r[last] != 0, r[u] != 0
			switch {
			case x && !y && z:
				ca++
				da += c.remove(count)
			case !x && y && z:
				cb++
				db += c.remove(count)
			case x && y && !z:
				cc++
				dc += c.remove(count + 1)
			}
		}
		best.consider(Fork{i, last, first, u, ca, da})
		best.consider(Fork{i, first, last, u, cb, db})
		best.consider(Fork{i, first, u, last, ca + cb - cc, da + db - dc})
	}
	return p, best, nil
}

// Cost(n)-Cost(n-1). A complete group may cost less than the tail
// it replaces. The bounded price fields keep even m deltas in int64.
func (c Cost) remove(n int32) int64 {
	if n%int32(c.Width) == 0 {
		return int64(c.Batch) - int64(c.Width-1)*int64(c.Item)
	}
	return int64(c.Item)
}

func (f *Fork) consider(x Fork) {
	if x.Saved >= 0 && (x.Reduction > f.Reduction || x.Reduction == f.Reduction && x.Saved > f.Saved) {
		*f = x
	}
}
