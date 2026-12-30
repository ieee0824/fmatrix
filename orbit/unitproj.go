package orbit

import (
	"math/bits"
	"math/rand/v2"
)

// UnitProjectionOptions controls the candidate search. Zero passes
// selects two. NoSigns forbids negative parent coefficients.
type UnitProjectionOptions struct {
	Passes  int
	Seed    uint64
	NoSigns bool
}

// UnitProjectionStats counts work done to choose the tree. Candidates
// includes the initial star, but not emission of the n selected edges.
// Keys counts projected coordinates evaluated to refine equal prefixes.
// Filled counts candidate edges between nonconsecutive positions on
// the cyclic list. Price is products plus additions per right-hand side.
type UnitProjectionStats struct {
	Candidates, Keys, Filled uint64
	Price                    int
}

// CompileUnitProjection uses the same groups, integer arithmetic and
// exact edge fitting as CompileUnits with Refit. It sorts by a shuffled
// two-coordinate representation of unit-aware distance. It evaluates
// at most n*(1+passes) candidates and keeps a tree after each pass.
// The answer need not be cheaper than Refit on any particular input.
// See docs/ORBIT_UNITPROJ.md for bounds and counterexamples.
func CompileUnitProjection(a []int64, m, n int, labels []int, g int, opt UnitProjectionOptions) (*Packed, UnitProjectionStats, error) {
	w, err := prepare(a, m, n, labels, g, Options{
		Search: Refit, Objective: Arithmetic, NoSigns: opt.NoSigns,
		Seed: opt.Seed, Passes: opt.Passes,
	})
	if err != nil {
		return nil, UnitProjectionStats{}, err
	}
	q := newUnitProjector(w)
	frame, extra := unitProjectionSources(opt.Seed)
	tree := q.star()
	for range w.opt.Passes {
		q.normalize(frame, extra.Uint64())
		q.shuffle(extra)
		q.refine()
		tree = q.augment(tree)
	}
	raw := w.emit(tree)
	p := raw.Pack()
	mul, add := p.Operations()
	if mul+add != raw.stat.Price || raw.stat.Price != raw.stat.SearchWeight {
		panic("orbit: inconsistent unit projection price")
	}
	q.stats.Candidates, q.stats.Price = raw.stat.Candidates, raw.stat.Price
	return p, q.stats, nil
}

// Match Refit's pivot permutations. A separate stream supplies the
// shared orientation bits and the independent order of the two keys.
func unitProjectionSources(seed uint64) (*rand.Rand, *rand.Rand) {
	return rand.New(rand.NewPCG(seed, 0x6398eb8508311e5d)),
		rand.New(rand.NewPCG(seed, 0xc6a4a7935bd1e995))
}

type projectionRun struct{ lo, hi int }

type unitProjector struct {
	w      *compiler
	keys   []int
	front  [2][]projectionRun
	parent []int
	batch  []edge
	stats  UnitProjectionStats
}

func newUnitProjector(w *compiler) *unitProjector {
	w.unit = true
	w.initFrame()
	q := &unitProjector{
		w:      w,
		keys:   make([]int, 2*w.height()),
		parent: make([]int, w.n+1),
		batch:  make([]edge, 0, w.n),
	}
	for i := range q.front {
		q.front[i] = make([]projectionRun, 0, w.n/2)
	}
	return q
}

func (q *unitProjector) star() []edge {
	w := q.w
	tree := make([]edge, w.n)
	for i := range tree {
		tree[i] = edge{0, i + 1, w.distance(0, i+1, true)}
	}
	return tree
}

// At two distinct deciding rows the parity bits disagree with
// probability 1/2 over a uniform mask. Every column uses the same mask.
// The coefficient itself is only changed by one sign for the full column.
func (q *unitProjector) normalize(rng *rand.Rand, mask uint64) {
	w := q.w
	for i := range w.order {
		w.order[i] = i
	}
	swap := func(i, j int) { w.order[i], w.order[j] = w.order[j], w.order[i] }
	rng.Shuffle(len(w.order), swap)
	w.pickPivots()
	if w.g > 1 {
		rng.Shuffle(len(w.order), swap)
	}
	q.orient(mask)
}

func (q *unitProjector) orient(mask uint64) {
	w := q.w
	w.sign[0] = 1
	for v := 1; v <= w.n; v++ {
		w.sign[v] = 1
		if w.opt.NoSigns {
			continue
		}
		for _, i := range w.order {
			x := w.value(i, v)
			if x == -x {
				continue // Includes the most negative signed word.
			}
			flip := bits.OnesCount64(mask&uint64(i))&1 != 0
			if (x < 0) != flip {
				w.sign[v] = -1
			}
			break
		}
	}
}

// The low key bit chooses one of the two matchings of adjacent words.
// Wrap before shifting. The last xor only changes the ordering of the
// resulting 63-bit symbols, placing small negatives next to zero.
func unitProjectionKey(x int64, key int) uint64 {
	return ((uint64(x) + uint64(key&1)) >> 1) ^ (uint64(1) << 62)
}

func (q *unitProjector) shuffle(rng *rand.Rand) {
	for i := range q.keys {
		q.keys[i] = i
	}
	rng.Shuffle(len(q.keys), func(i, j int) {
		q.keys[i], q.keys[j] = q.keys[j], q.keys[i]
	})
}

// MSD lexicographic order on the real columns. A singleton prefix has
// found its final position and is never read again. Only disjoint runs
// of length >=2 survive, so each of the two frontiers fits in n/2 slots.
func (q *unitProjector) refine() {
	w := q.w
	cols := w.cols[:w.n]
	for i := range cols {
		cols[i] = i + 1
	}
	if len(cols) < 2 {
		return
	}
	active := append(q.front[0][:0], projectionRun{0, w.n})
	next := q.front[1][:0]
	for _, key := range q.keys {
		if len(active) == 0 {
			break
		}
		next = next[:0]
		for _, r := range active {
			ids := cols[r.lo:r.hi]
			q.stats.Keys += uint64(len(ids))
			for _, v := range ids {
				w.keys[v] = unitProjectionKey(w.value(key>>1, v), key)
			}
			w.sort(ids)
			for i := r.lo; i < r.hi; {
				j := i + 1
				for j < r.hi && w.keys[cols[j]] == w.keys[cols[i]] {
					j++
				}
				if j-i > 1 {
					next = append(next, projectionRun{i, j})
				}
				i = j
			}
		}
		active, next = next, active
	}
}

// Keep every adjacent pair, except those already in the retained tree.
// Spend spare fits by increasing cyclic separation. Each unordered pair
// occurs once, including the diameters of an even cycle. At most n-1
// rejected pairs can be in the tree, so there are fewer than 2n probes.
func (q *unitProjector) augment(tree []edge) []edge {
	w := q.w
	// rootTree rewrites its input and drops prices. Orient a temporary
	// copy in the candidate buffer, then reuse it for this pass.
	oriented := append(q.batch[:0], tree...)
	for _, e := range rootTree(oriented, w.n) {
		q.parent[e.v] = e.u
	}
	cols := w.cols[:w.n]
	next := q.batch[:0]
	for gap := 1; gap <= w.n/2 && len(next) < w.n; gap++ {
		limit := w.n
		if 2*gap == w.n {
			limit = gap
		}
		for i := 0; i < limit && len(next) < w.n; i++ {
			u, v := cols[i], cols[(i+gap)%w.n]
			if q.parent[u] == v || q.parent[v] == u {
				continue
			}
			next = append(next, edge{u, v, w.distance(u, v, true)})
			if gap > 1 {
				q.stats.Filled++
			}
		}
	}
	return overlay(tree, next, w.maxEdge(), w.n)
}
