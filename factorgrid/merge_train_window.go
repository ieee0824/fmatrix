package factorgrid

// All tests here depend only on equality among prefix values within
// the candidate interval. Changing the representative can translate
// the prefixes and reverse all signs. It cannot change the result
// of a test. In particular the choice of cover must be global.
type trainCursor struct {
	base, at int
	runs     uint64
}

// index starts at the beginning of the equal-value class. The
// current site itself cannot precede cut, so it serves as a sentinel.
func (c *trainCursor) skip(index []int, v []trainPrefix, cut int32, dest *int32, j uint64) uint64 {
	for int32(c.base+index[c.at]) < cut {
		i := int32(c.base + index[c.at])
		if v[i].first == i {
			c.runs++
		}
		c.at++
	}
	*dest = -1
	if c.at > 0 {
		*dest = int32(c.base + index[c.at-1])
	}
	// j gaps. Each pairs with at most h prior runs outside the
	// suffix. PairRuns already covers one iteration for each gap.
	h := c.runs
	if h < 2 {
		return 0
	}
	return (h - 1) * (2*j - h) / 2
}

// The suffix may contain at most three labels. With three, one
// label must occur in a single run. Adding a fourth label makes
// the window invalid until one disappears. Count runs, not sites.
type trainLabels struct {
	value [4]int64
	count [4]int
}

func (w *trainLabels) change(x int64, step int) {
	at := -1
	for i, n := range w.count {
		if n == 0 {
			at = i
		} else if w.value[i] == x {
			w.count[i] += step
			return
		}
	}
	w.value[at] = x
	w.count[at] = step
}
func (w *trainLabels) valid() bool {
	n := 0
	one := false
	for _, c := range w.count {
		if c > 0 {
			n++
		}
		if c == 1 {
			one = true
		}
	}
	return n <= 2 || n == 3 && one
}
func (w *trainLabels) cross(x int64) uint64 {
	n := 0
	prod := uint64(1)
	for j, c := range w.count {
		if c != 0 && w.value[j] != x {
			n++
			prod *= uint64(c)
		}
	}
	if n == 2 {
		return prod
	}
	return 0
}

func trainWindows(v []trainPrefix, start, end int, s *MergeTrainStats) {
	var labels trainLabels
	inner, wide := int32(start), int32(start)
	for id := int32(start); id <= int32(end); {
		x := v[id].value
		if id > int32(start) {
			prev := v[id-1].first
			if prev > int32(start) && v[prev-1].value != x {
				inner = prev
			}
		}
		labels.change(x, 1)
		for !labels.valid() {
			labels.change(v[wide].value, -1)
			wide = v[wide].last + 1
		}
		stop := v[id].last + 1
		s.OutlierExtra += uint64(stop-id) * labels.cross(x)
		for j := id; j < stop; j++ {
			v[j].inner = inner
			v[j].wide = wide
		}
		id = stop
	}
}

func (z *trainSweep) inside(p trainPrefix) int32 {
	if z.exact && z.outlier {
		return p.wide
	}
	return p.inner
}
func (z *trainSweep) outside(p trainPrefix) int32 {
	if z.exact && z.outlier {
		return p.far
	}
	return p.jump
}

// The three cuts have different values if the first two cuts
// are in runs of the two labels other than P_r. Their last runs
// end just before the current run and the two-label suffix.
func (z *trainSweep) cross(v []trainPrefix, k, f int, w int64) {
	bound := v[k].wide
	third := v[k].inner - 1
	if third < bound {
		return
	}
	for i := v[k].first - 1; i >= bound; i = v[v[i].first].prev {
		for j := third; j >= bound; j = v[v[j].first].prev {
			a, b := min(i, j), max(i, j)
			z.box(z.sites[v[a].first].lo, min(f, z.sites[a].hi),
				z.sites[v[b].first].lo, z.sites[b].hi, trainCell{cancel: -w})
		}
	}
}

// A left-anchored representative covers every greater r after
// entering at g. Its contribution to twice the cancellations
// only lasts until the advancing suffix excludes this site.
func (z *trainSweep) left(i int, v []trainPrefix, price trainCell) {
	q := z.sites[i]
	for u := v[i].last; ; {
		a := z.sites[u].hi + 1
		next := v[u].next
		b := z.d - 1
		if next >= 0 {
			b = z.sites[next].lo - 1
		}
		z.box(q.lo, q.hi, a, b, price)
		if next < 0 {
			break
		}
		u = v[next].last
	}
}
