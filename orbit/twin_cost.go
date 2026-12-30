package orbit

// A real or virtual edge on one axis. On the other axis p signed
// transfers can suppress at most p nonzeros. Every distinct nonzero
// magnitude must be introduced once, regardless of transfer count.
type twinCost struct {
	a            []int64
	size, width  int
	step, stride int
	w            *twinWords
}

func (v twinCost) symbols(x, y int, neg bool) (types, nonzero int) {
	ids := v.w.ids[:0]
	for j := range v.width {
		z := twinDelta(v.a, j*v.stride, x, y, v.step, neg)
		if z != 0 {
			v.w.keys[j] = twinKey(z)
			ids = append(ids, j)
		}
	}
	v.w.sort(ids)
	var prev uint64
	for _, i := range ids {
		k := v.w.keys[i]
		if k != prev {
			types++
			prev = k
		}
	}
	return types, len(ids)
}

func (v twinCost) estimate(x, y, limit int) (int, bool) {
	d, z := v.symbols(x, y, false)
	p := max(d, z-limit)
	if y >= 0 && p > 0 {
		e, w := v.symbols(x, y, true)
		q := max(e, w-limit)
		if q < p || q == p && w < z {
			return q, true
		}
	}
	return p, false
}

func (v twinCost) profile(other int) linksProfile {
	return linkCurve(v.size, func(u, w int) int {
		p, _ := v.estimate(w-1, u-1, other)
		return p
	})
}

func (v twinCost) project(p linksProfile, links, limit int) twinShape {
	t := twinStar(v.size)
	for i, e := range rootTree(p.tree(links), v.size) {
		x, y := e.v-1, e.u-1
		t.order[i] = x
		t.parent[x] = y
		_, t.negative[x] = v.estimate(x, y, limit)
	}
	return t
}

// For a fixed opposite tree, minimize the actual support plus
// transfer price. Evaluate each unordered pair only once, without
// retaining the transformed dense matrix or a distance table.
func (v twinCost) exact(other twinShape) twinShape {
	n := v.size
	t := twinStar(n)
	used := make([]bool, n)
	best := make([]int, n)
	for i := range best {
		best[i] = 2*v.width + 2
	}
	prev := -1
	for k := range n {
		next := -1
		for i := range n {
			if used[i] {
				continue
			}
			plus, minus := 0, 0
			for j, q := range other.parent {
				x := twinDelta(v.a, i*v.step, j, q, v.stride, other.negative[j])
				var y int64
				if prev >= 0 {
					y = twinDelta(v.a, prev*v.step, j, q, v.stride, other.negative[j])
				}
				if x != y {
					plus++
				}
				if x != -y {
					minus++
				}
			}
			cost := 2 * min(plus, minus)
			if prev >= 0 {
				cost++
			}
			if cost < best[i] {
				best[i], t.parent[i], t.negative[i] = cost, prev, minus < plus
			}
			if next < 0 || best[i] < best[next] {
				next = i
			}
		}
		used[next] = true
		t.order[k] = next
		prev = next
	}
	return t
}

// A bucket uses the right endpoint for the number of transfers
// on the other axis, so every member is a valid relaxation.
type twinBand struct {
	through int
	curve   linksProfile
}

func (v twinCost) bands(b int) []twinBand {
	count := min(v.width, b)
	out := make([]twinBand, count)
	for i := range count {
		hi := v.width - 1
		if count > 1 {
			hi = int(int64(hi) * int64(i) / int64(count-1))
		}
		out[i] = twinBand{hi, v.profile(hi)}
	}
	return out
}

func twinBandBest(rows, cols []twinBand, rb, cb, span int) (lower, ri, ci, rt, ct int) {
	minValue := int(^uint(0) >> 1)
	a := 0
	for i := range len(rows[0].curve.price) {
		if i > cols[a].through {
			a++
		}
		b := 0
		for j := range len(cols[0].curve.price) {
			if j > rows[b].through {
				b++
			}
			need := max(rows[b].curve.price[i], cols[a].curve.price[j], rb-i, cb-j, span-i-j)
			price := 2*need + i + j
			if price < minValue {
				minValue = price
				ri, ci, rt, ct = b, a, i, j
			}
		}
	}
	return minValue, ri, ci, rt, ct
}
