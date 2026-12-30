package orbit

import "math/rand/v2"

func (w *compiler) initFrame() {
	w.order = make([]int, w.height())
	w.pivot = make([]int, w.g)
	w.cols = make([]int, w.n+1)
	w.sign = make([]int64, w.n+1)
}

func (w *compiler) normalize(rng *rand.Rand) {
	for j := range w.order {
		w.order[j] = j
	}
	rng.Shuffle(len(w.order), func(i, j int) { w.order[i], w.order[j] = w.order[j], w.order[i] })
	w.pickPivots()
	if w.g > 1 {
		// A second independent order keeps large groups from
		// dominating the choice of the shared sign. Conditional on the
		// offsets the remaining action is just a global sign.
		rng.Shuffle(len(w.order), func(i, j int) { w.order[i], w.order[j] = w.order[j], w.order[i] })
	}
	w.orient()
}

func (w *compiler) group(i int) int {
	if w.g < 2 {
		return 0
	}
	if i >= w.m {
		return i - w.m
	}
	return w.labels[i]
}

// A common uniform permutation selects one uniform pivot per group.
func (w *compiler) pickPivots() {
	for j := range w.pivot {
		w.pivot[j] = -1
	}
	if w.g > 0 {
		for _, i := range w.order {
			g := w.group(i)
			if w.pivot[g] < 0 {
				w.pivot[g] = i * w.n
			}
		}
	}
}

// After offsets are fixed, the first residual unequal to its own
// negative fixes the common sign. The same permutation is used
// for orientation and lexicographic sorting.
func (w *compiler) orient() {
	w.sign[0] = 1
	for c := 1; c <= w.n; c++ {
		w.sign[c] = 1
		if w.opt.NoSigns {
			continue
		}
		for _, i := range w.order {
			q := w.at(i*w.n, c)
			if w.g > 0 {
				q -= w.at(w.pivot[w.group(i)], c)
			}
			if q == -q {
				continue
			}
			if q < 0 {
				w.sign[c] = -1
			}
			break
		}
	}
}

func (w *compiler) value(i, c int) int64 {
	if c == 0 {
		return 0
	}
	q := w.at(i*w.n, c)
	if w.g > 0 {
		q -= w.at(w.pivot[w.group(i)], c)
	}
	return w.sign[c] * q
}

func (w *compiler) distance(u, v int, exact bool) int {
	w.visits++
	if exact {
		_, n := w.fit(u, v)
		return w.charge(u, v, n)
	}
	n := 0
	if w.unit {
		for i := range w.height() {
			n += unitCost(w.value(i, u) - w.value(i, v))
		}
	} else {
		for i := range w.height() {
			if w.value(i, u) != w.value(i, v) {
				n++
			}
		}
	}
	return w.charge(u, v, n)
}

func (w *compiler) height() int {
	if w.opt.Objective == Arithmetic {
		return w.m + w.g
	}
	return w.m
}
func (w *compiler) charge(u, v, n int) int {
	if w.opt.Objective == Arithmetic {
		if !w.unit {
			n *= 2
		}
		if u != 0 && v != 0 {
			n++
		}
	}
	return n
}
func (w *compiler) maxEdge() int {
	if w.unit {
		return 2*w.height() + 1
	}
	return w.charge(1, 1, w.height())
}

// Sorting records from the last row back toward the first keeps
// every common prefix in a single contiguous block. Use exactly n
// candidate edges, including the virtual zero column.
func (w *compiler) near() []edge {
	for j := range w.cols {
		w.cols[j] = j
	}
	for p := len(w.order) - 1; p >= 0; p-- {
		i := w.order[p]
		for c := range w.cols {
			w.keys[c] = uint64(w.value(i, c))
		}
		w.sort(w.cols)
	}
	tree := make([]edge, w.n)
	for j := range tree {
		u, v := w.cols[j], w.cols[j+1]
		tree[j] = edge{u, v, w.distance(u, v, w.opt.Search == Refit)}
	}
	return tree
}
