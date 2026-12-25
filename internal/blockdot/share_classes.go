//go:build armprobe || chainbench

package blockdot

// A profile represents every nondominated choice inside one fixed
// interval. Start at minimum storage, breaking ties on array traffic.
// Each move of type d costs d extra halfwords and saves 4-d halfwords
// of traffic. There are only three possible positive trade-offs.
type shareProfile struct {
	capacity, access int
	moves            [3]int
}

func classMove(f, t int) (shared bool, upgrade int) {
	dc, da := f+t+5-f*t, 5*f+3*t+5-3*f*t
	if dc < 0 && da > 0 {
		return true, -dc
	}
	if dc > 0 && da < 0 {
		return false, dc
	}
	return dc < 0 || dc == 0 && da < 0, 0
}

func (p *shareProfile) change(f, t, delta int) {
	if f == 0 {
		return
	}
	shared, move := classMove(f, t)
	if shared {
		p.capacity += delta * (f + t + 5)
		p.access += delta * (5*f + 3*t + 5)
	} else {
		p.capacity += delta * f * t
		p.access += delta * 3 * f * t
	}
	if move != 0 {
		p.moves[move-1] += delta
	}
}

// A position may have a different price in each virtual row.
// The entire class still has to choose one of the two encodings.
func classAmount(f, t int, sum int64) int64 {
	direct := int64(t) * sum
	if f < 2 || t < 2 {
		return direct
	}
	return min(direct, 144*int64(f)+16*int64(shareBuildA32(t)))
}

// Group membership evolves identically for the capacity frontier and
// nonuniform prices. The latter needs the total row price in each class.
// Sweep suffixes ending at end, feeding one edge at a time to the DP.
type classSweep struct {
	owner      []int
	nodes      []cutClass
	points     []uint16
	sum        []int64
	free, used int
	profile    shareProfile
	cost       int64
}

func newClassSweep(groups int, points []uint16) *classSweep {
	w := &classSweep{owner: make([]int, groups), nodes: make([]cutClass, groups+1), points: points}
	if points != nil {
		w.sum = make([]int64, groups+1)
	}
	return w
}

func (w *classSweep) create(n uint16) int {
	id := w.free
	if id != 0 {
		w.free = w.nodes[id].link
	} else {
		w.used++
		id = w.used
	}
	w.nodes[id] = cutClass{positions: n}
	if w.sum != nil {
		w.sum[id] = 0
	}
	return id
}

func (w *classSweep) change(id, g, delta int) {
	p := &w.nodes[id]
	n := int(p.positions)
	if w.points == nil {
		w.profile.change(p.members, n, -1)
		p.members += delta
		w.profile.change(p.members, n, 1)
	} else {
		x := w.sum[id]
		y := x + int64(delta)*int64(w.points[g])
		w.cost += classAmount(p.members+delta, n, y) - classAmount(p.members, n, x)
		w.sum[id] = y
		p.members += delta
	}
}

func (w *classSweep) extend(col []int, stamp uint16) {
	first := 0
	for _, g := range col {
		id := w.owner[g]
		if id == 0 {
			if first == 0 {
				first = w.create(1)
			}
			w.owner[g] = first
			w.change(first, g, 1)
			continue
		}
		p := &w.nodes[id]
		if p.stamp != stamp {
			if p.members == 1 {
				// A singleton remains direct at every price.
				p.positions++
				if w.points == nil {
					w.profile.capacity++
					w.profile.access += 3
				} else {
					w.cost += int64(w.points[g])
				}
				continue
			}
			p.stamp = stamp
			p.link = w.create(p.positions + 1)
		}
		w.change(id, g, -1)
		w.change(p.link, g, 1)
		w.owner[g] = p.link
		if p.members == 0 {
			p.link, w.free = w.free, id
		}
	}
}

func (w *classSweep) sweep(ptr, ids []int, end, limit int, visit func(int)) {
	start := max(0, end-limit)
	w.used, w.free, w.cost, w.profile = 0, 0, 0, shareProfile{}
	for i := end - 1; i >= start; i-- {
		w.extend(ids[ptr[i]:ptr[i+1]], uint16(end-i))
		visit(i)
	}
	touched := ids[ptr[start]:ptr[end]]
	if len(touched) >= len(w.owner) {
		clear(w.owner)
	} else {
		for _, g := range touched {
			w.owner[g] = 0
		}
	}
}
