package factorgrid

// A site is an inclusive interval of boundary indices with the same
// set of structural nonzeros strictly before it. For each nonempty
// row there is one more site than there are nonzeros.
type trainSite struct {
	lo, hi              int
	f, g                int
	row                 int
	nextStep, nextEnter int
}

// first/last delimit the maximal consecutive run of this value.
// prev/next link equal values in a row, using -1 as a sentinel.
type trainPrefix struct {
	value                   int64
	first, last, prev, next int32
	// Maximal suffixes with two distinct values, or two plus
	// a single extra run. jump points just outside each suffix
	// at the last site equal to the right prefix, if one exists.
	inner, wide, jump, far int32
}

type trainSweep struct {
	d, width             int
	sites                []trainSite
	prefix               []trainPrefix
	step, enter, current []int
	delta                []trainCell
	exact, runs, outlier bool
	packed, bits         *trainMask
}

// Put each original row immediately before its negative, never after
// the other physical rows. For one active restriction the leading
// physical row has both orientations ahead of every other contender.
// Its original copy beats its own negative if they coincide. Thus
// keeping just the even outputs gives exactly one representative,
// even for a restriction invariant under negation.
func trainRepresentatives(core []mergeEntry, d, rows int) (f, g []int) {
	e := make([]mergeEntry, 2*len(core))
	for i, item := range core {
		item.out *= 2
		e[i*2] = item
		item.out++
		item.value = -item.value
		e[i*2+1] = item
	}
	f, g = make([]int, len(core)), make([]int, len(core))
	for _, back := range []bool{false, true} {
		mergeMarkedScan(d, 2*rows, e, back, nil, nil, nil, func(j, c int) {
			if j&1 != 0 {
				return
			}
			if back {
				g[j/2] = d - c
			} else {
				f[j/2] = c
			}
		})
	}
	return
}

func newTrainSweep(core []mergeEntry, origin []int, rows int, x []int64, width int, s *MergeTrainStats) *trainSweep {
	k, n := len(origin), len(core)+rows
	z := &trainSweep{
		d: k, width: width, sites: make([]trainSite, n), prefix: make([]trainPrefix, n*width),
		step: make([]int, k+1), enter: make([]int, k+1), current: make([]int, rows),
	}
	f, g := trainRepresentatives(core, k, rows)
	binary := make([]uint64, rows*width)
	// trainCore supplies consecutive dense row IDs and sorted coordinates.
	for a := 0; a < len(core); {
		b := a + 1
		for b < len(core) && core[b].out == core[a].out {
			b++
		}
		row := core[a].out
		z.current[row] = a + row
		for j := a; j <= b; j++ {
			id := row + j
			t := trainSite{lo: 0, hi: k, f: -1, g: k + 1, row: row}
			if j > a {
				t.lo, t.f = core[j-1].leaf+1, f[j-1]
				t.nextStep = z.step[t.lo]
				z.step[t.lo] = id + 1
			}
			if j < b {
				t.hi, t.g = core[j].leaf, g[j]
				if t.g <= k {
					t.nextEnter = z.enter[t.g]
					z.enter[t.g] = id + 1
				}
			}
			z.sites[id] = t
		}
		for j := range width {
			v := z.prefix[j*n : (j+1)*n]
			for at := a; at < b; at++ {
				u := core[at]
				v[row+at+1].value = v[row+at].value + u.value*x[origin[u.leaf]*width+j]
			}
			before := s.BinaryExtra
			trainLink(v, a+row, b+row, s)
			binary[row*width+j] = s.BinaryExtra - before
		}
		a = b
	}
	z.pack(binary, s)
	return z
}

// For a value occurring in b separated runs and at a total of n
// sites, both directions visit n*(b-1) other runs. For cancellation
// only the earlier runs matter. At a site with j earlier runs we
// enumerate j gaps paired with their left neighbors, then choose(j,2)
// additional pairs of a gap and an earlier run.
func trainLink(v []trainPrefix, start, end int, s *MergeTrainStats) {
	for j := start; j <= end; j++ {
		v[j].first = int32(j)
		if j > start && v[j-1].value == v[j].value {
			v[j].first = v[j-1].first
		}
		v[j].prev, v[j].next = -1, -1
	}
	for j := end; j >= start; j-- {
		v[j].last = int32(j)
		if j < end && v[j+1].value == v[j].value {
			v[j].last = v[j+1].last
		}
	}
	indices := linearOrder(end-start+1, func(j int) uint64 { return uint64(v[start+j].value) })
	trainWindows(v, start, end, s)
	prev := -1
	for pos, id := range indices {
		j := start + id
		if pos > 0 && v[prev].value == v[j].value {
			v[prev].next = int32(j)
			v[j].prev = int32(prev)
		}
		prev = j
	}
	for len(indices) > 0 {
		value := v[start+indices[0]].value
		var count, runs uint64
		group := indices
		small, large := trainCursor{base: start}, trainCursor{base: start}
		for len(indices) > 0 {
			j := start + indices[0]
			if v[j].value != value {
				break
			}
			indices = indices[1:]
			if int(v[j].first) == j {
				runs++
			}
			if runs > 2 {
				s.TripleRuns += (runs - 1) * (runs - 2) / 2
			}
			s.BinaryExtra += small.skip(group, v, v[j].inner, &v[j].jump, runs-1)
			s.OutlierExtra += large.skip(group, v, v[j].wide, &v[j].far, runs-1)
			count++
		}
		s.PairRuns += count * (runs - 1)
	}
}
