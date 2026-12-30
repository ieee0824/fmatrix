package factorgrid

// MergeBoundaryCuts counts shared values between successive outputs in
// the construction direction. ByRows means outputs are matrix columns.
// Index i of First and Minimum is the count immediately after i outputs,
// including empty outputs. Both slices start and end with zero.
//
// First is the FirstUse policy. Minimum allows early evaluation; a single
// schedule attains *all* its entries. FirstLive and Live are the respective
// maxima. Neither measures temporary space during a computation.
//
// At and Until give the latest such schedule, in one-based output stages.
// Value u is live after output i iff At[u] <= i < Until[u]. Values are
// numbered by repeated products in product-instruction order, then by
// multiply-used sums in addition-instruction order, as in the folded tape.
// Shared counts the sums only. Eligible counts values whose last use can
// precede its FirstUse stage. Advanced counts values generated early, and
// Detached counts those with no direct use in their generation stage.
// Those two statistics describe this witness, not separate objectives.
type MergeBoundaryCuts struct {
	ByRows                           bool
	Shared, SharedProducts, Eligible int
	FirstLive, Live                  int
	Advanced, Detached               int
	First, Minimum                   []int
	At, Until                        []int
}

// BoundaryCuts analyzes the fixed DAG of p without changing its program.
// Raw inputs are freely available. As in FirstUse, products are evaluated
// once, and single-use sums are folded into their consumers. Each remaining
// expression is indivisible across output boundaries. No recomputation,
// partial output storage, or rereading outputs is allowed.
//
// This is a planning bound, not an executable or a WorkLen. See
// docs/MERGE_CUTS.md for the flow algorithm and its limitations.
func (p *MergeTree) BoundaryCuts() (MergeBoundaryCuts, error) {
	if p == nil || p.Rows() == 0 || p.Cols() == 0 {
		return MergeBoundaryCuts{}, ErrShape
	}
	a := unpackTape(&p.program)
	d := foldedCutDAG(&a)
	z := d.solve()
	z.ByRows = p.reverse
	return z, nil
}

type mergeCutUse struct{ value, consumer int }

// first is the first reachable output. direct is the last *direct*
// output use, with 1 as a harmless lower bound when there is none.
type mergeCutDAG struct {
	outputs, products int
	first, direct     []int
	uses              []mergeCutUse
}

func foldedCutDAG(a *tapeGraph) mergeCutDAG {
	for i := range a.gates {
		a.gates[i].keep = a.gates[i].uses > 1
	}
	t := a.encode(false, 0)
	d := mergeCutDAG{outputs: len(a.roots)}
	sums := len(t.lengths) - d.outputs

	// A product used once costs no space between outputs. It can be
	// evaluated with its sole consumer, even if that consumer moves.
	id := make([]int, len(a.products))
	for _, ref := range t.refs {
		if i := int(ref) - 1 - a.inputs; i >= 0 && i < len(id) {
			id[i]++
		}
	}
	for i, uses := range id {
		id[i] = -1
		if uses > 1 {
			id[i] = d.products
			d.products++
		}
	}
	h := d.products + sums
	d.first = make([]int, h)
	d.direct = make([]int, h)
	for u := range h {
		d.first[u], d.direct[u] = d.outputs, 1
	}

	// The tape lists shared sums in topological order, then the outputs.
	// In a backward scan each consumer already has its earliest deadline.
	hi := len(t.refs)
	for i := len(t.lengths) - 1; i >= 0; i-- {
		lo := hi - int(t.lengths[i])
		for _, ref := range t.refs[lo:hi] {
			u := int(ref) - 1 - a.inputs
			if u < 0 {
				continue
			}
			if u < len(id) {
				u = id[u]
				if u < 0 {
					continue
				}
			} else {
				u = d.products + (u - len(id))
			}
			if i >= sums {
				out := i - sums + 1
				d.first[u] = min(d.first[u], out)
				d.direct[u] = max(d.direct[u], out)
			} else {
				v := d.products + i
				d.uses = append(d.uses, mergeCutUse{u, v})
				d.first[u] = min(d.first[u], d.first[v])
			}
		}
		hi = lo
	}
	return d
}

func (d *mergeCutDAG) solve() MergeBoundaryCuts {
	h := len(d.first)
	z := MergeBoundaryCuts{
		Shared: h - d.products, SharedProducts: d.products,
		First: make([]int, d.outputs+1), Minimum: make([]int, d.outputs+1),
		At: append([]int(nil), d.first...), Until: append([]int(nil), d.direct...),
	}
	for _, e := range d.uses {
		u := e.value
		z.Until[u] = max(z.Until[u], d.first[e.consumer])
	}
	for u, p := range d.first {
		z.First[p]++
		z.First[z.Until[u]]--
		z.Minimum[p]++
		if z.Until[u] > d.direct[u] {
			z.Eligible++
		} else {
			// This release time cannot change, whatever the schedule.
			z.Minimum[d.direct[u]]--
		}
	}
	if z.Eligible > 0 {
		d.sweep(&z)
		d.witness(&z)
	}
	for i := 1; i <= d.outputs; i++ {
		z.First[i] += z.First[i-1]
		z.Minimum[i] += z.Minimum[i-1]
		z.FirstLive = max(z.FirstLive, z.First[i])
		z.Live = max(z.Live, z.Minimum[i])
	}
	return z
}

func (d *mergeCutDAG) witness(z *MergeBoundaryCuts) {
	copy(z.Until, d.direct)
	same := make([]bool, len(d.first))
	for _, e := range d.uses {
		u, v := e.value, e.consumer
		z.Until[u] = max(z.Until[u], z.At[v])
		if z.At[u] == z.At[v] {
			same[u] = true
		}
	}
	for u, p := range d.first {
		if z.At[u] < p {
			z.Advanced++
			// A direct output cannot precede the first reachable output.
			if !same[u] {
				z.Detached++
			}
		}
	}
}

// A generation node X_u is u. A release node Y_u exists only when
// advancing a consumer could permit an earlier release of u. Each Y
// gets one unit from the source. The source and sink are implicit.
func (d *mergeCutDAG) sweep(z *MergeBoundaryCuts) {
	h := len(d.first)
	r := z.Eligible
	n := h + r
	f := mergeCutFlow{
		edges: make([][]mergeCutArc, n),
		via:   make([]int, n),
	}
	// Each node has one unit sink edge. Store its activation in a
	// bucket of one-based links. At boundary i, edges with date > i
	// have been activated. Their flow never decreases.
	head := make([]int, d.outputs+1)
	next := make([]int, n)
	terminal := func(v, date int) {
		next[v], head[date] = head[date], v+1
	}
	y := make([]int, h)
	for u, date := range d.first {
		terminal(u, date)
		if z.Until[u] > d.direct[u] {
			v := h + len(f.queue)
			y[u] = v
			terminal(v, d.direct[u])
			f.via[v] = -1
			f.queue = append(f.queue, v)
		}
	}
	for _, e := range d.uses {
		u, v := e.value, e.consumer
		f.link(v, u, r+1) // computing v requires u
		if y[u] != 0 && d.first[v] > d.direct[u] {
			f.link(y[u], v, r+1) // releasing u requires v
		}
	}
	f.search()
	for j := d.outputs; j > 0; j-- {
		for k := head[j]; k != 0; k = next[k-1] {
			v := k - 1
			if f.via[v] == 0 {
				continue
			}
			// Adding this terminal increases the flow by exactly one.
			// Each accepted date cancels one unit of the prefix count.
			z.Minimum[j]--
			f.augment(v, j, z.At)
		}
	}
}

// Internal arcs are paired. via[v] is 0 if v is unreachable, -1 for an
// unused source edge, or 1 + the local reverse arc on the search tree.
type mergeCutArc struct{ to, rev, left int }

type mergeCutFlow struct {
	edges [][]mergeCutArc
	via   []int
	queue []int
	old   []int
}

func (f *mergeCutFlow) link(u, v, capacity int) {
	a, b := len(f.edges[u]), len(f.edges[v])
	f.edges[u] = append(f.edges[u], mergeCutArc{v, b, capacity})
	f.edges[v] = append(f.edges[v], mergeCutArc{u, a, 0})
}

func (f *mergeCutFlow) search() {
	for i := 0; i < len(f.queue); i++ {
		for _, e := range f.edges[f.queue[i]] {
			if e.left > 0 && f.via[e.to] == 0 {
				f.via[e.to] = e.rev + 1
				f.queue = append(f.queue, e.to)
			}
		}
	}
}

func (f *mergeCutFlow) augment(v, date int, at []int) {
	for f.via[v] > 0 {
		back := &f.edges[v][f.via[v]-1]
		back.left++
		f.edges[back.to][back.rev].left--
		v = back.to
	}

	// The source edge at v is now spent. Only the old reachable
	// component containing v can change: every new residual arc has
	// both ends on the augmenting path. Forget its search tree and
	// retain the other unused source edges as new search roots.
	f.old = append(f.old[:0], v)
	f.via[v] = 0
	f.queue = f.queue[:0]
	for i := 0; i < len(f.old); i++ {
		for _, e := range f.edges[f.old[i]] {
			u := e.to
			if f.via[u] == 0 {
				continue
			}
			if f.via[u] == -1 {
				f.queue = append(f.queue, u)
			}
			f.via[u] = 0
			f.old = append(f.old, u)
		}
	}
	for _, u := range f.queue {
		f.via[u] = -1
	}
	f.search()
	// Once a node drops out it can never re-enter. X_u is still
	// forced to be ready at its first output even if it dropped sooner.
	for _, u := range f.old {
		if u < len(at) && f.via[u] == 0 {
			at[u] = min(at[u], date)
		}
	}
}
