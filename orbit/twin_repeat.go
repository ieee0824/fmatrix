package orbit

import (
	"math/bits"
	"slices"
	"unsafe"
)

// TwinRepeatPlan stores the chosen prefix of signed difference stages
// as a single execution tape. No one-stage lower bound applies to it.
type TwinRepeatPlan struct {
	core   TwinPlan
	layers int
}

func (p *TwinRepeatPlan) Rows() int     { return p.core.Rows() }
func (p *TwinRepeatPlan) Cols() int     { return p.core.Cols() }
func (p *TwinRepeatPlan) RowLinks() int { return p.core.RowLinks() }
func (p *TwinRepeatPlan) ColLinks() int { return p.core.ColLinks() }

// Layers is zero for the direct sparse product.
func (p *TwinRepeatPlan) Layers() int { return p.layers }

// Operations counts one product and one add per nonzero term, plus
// one addition or subtraction per transfer, for one input vector.
func (p *TwinRepeatPlan) Operations() (products, adds int) { return p.core.Operations() }

func (p *TwinRepeatPlan) RetainedBytes() uint64 {
	return p.core.RetainedBytes() + uint64(unsafe.Sizeof(*p)-unsafe.Sizeof(p.core))
}

func (p *TwinRepeatPlan) WorkLen(width int) int {
	if p == nil {
		return 0
	}
	return p.core.WorkLen(width)
}

// Mul computes the actual input matrix times x modulo 2^64. The input
// and output may overlap. Work must be disjoint from both.
func (p *TwinRepeatPlan) Mul(y, x []int64, width int, work []int64) error {
	if p == nil {
		return ErrShape
	}
	return p.core.Mul(y, x, width, work)
}

// CompileTwinRepeat tries successive signed chains in increasing order
// of the sum of magnitudes. At each depth it also scores shorter chains
// and independent two-by-two components as terminal alternatives. The
// optional limit defaults to three. Zero requests the direct sparse plan.
// Ties favor an earlier stop. Prices can rise before they fall.
//
// The product is exact for any valid rectangular matrix. Only the
// compression ratio depends on structure. See docs/ORBIT_TWIN_REPEAT.md.
func CompileTwinRepeat(a []int64, m, n int, limit ...int) (*TwinRepeatPlan, error) {
	if !valid(m, n) || len(a) != m*n || len(limit) > 1 {
		return nil, ErrShape
	}
	depth := 3
	if len(limit) == 1 {
		depth = limit[0]
	}
	if depth < 0 || depth > maxElements {
		return nil, ErrShape
	}
	best := 0
	for _, x := range a {
		if x != 0 {
			best += 2
		}
	}
	emptyR, emptyC := twinStar(m), twinStar(n)
	if depth == 0 || best <= 2 {
		p := twinMaterialize(a, m, n, emptyR, emptyC, 0)
		return &TwinRepeatPlan{core: *p}, nil
	}
	w := newTwinWords(max(m, n))
	rows, cols := make([]twinRepeatLine, m), make([]twinRepeatLine, n)
	var rowTape, colTape []twinStep
	var chosen *TwinPlan
	atRow, atCol, layers := 0, 0, 0
	cur := a
	for stage := 1; stage <= depth; stage++ {
		clear(rows)
		clear(cols)
		raw := 0
		for i := range m {
			for j, x := range cur[i*n:][:n] {
				if x != 0 {
					rows[i].add(j, twinKey(x))
					cols[j].add(i, twinKey(x))
					raw++
				}
			}
		}
		r := twinRepeatOrder(w, cur, rows, n, n, 1)
		c := twinRepeatOrder(w, cur, cols, m, 1, n)
		spent := len(rowTape) + len(colTape)
		links := r.chain.links() + c.chain.links()
		if links == 0 {
			break
		}
		// All prices below include both the history and the last step.
		price := best
		var lastR, lastC twinShape
		offer := func(row, col twinShape, local int) {
			if spent+local < price {
				price, lastR, lastC = spent+local, row, col
			}
		}
		offer(r.cut, emptyC, 2*raw-r.gain)
		offer(emptyR, c.cut, 2*raw-c.gain)
		offer(r.chain, c.chain, 2*twinTerms(cur, m, n, r.chain, c.chain)+links)
		if r.gain != 0 && c.gain != 0 && (r.dropped || c.dropped) {
			offer(r.cut, c.cut, 2*twinTerms(cur, m, n, r.cut, c.cut)+r.cut.links()+c.cut.links())
		}
		if pr, pc, gain := twinRepeatBlocks(cur, rows, cols); gain != 0 {
			offer(pr, pc, 2*raw-gain)
		}
		if price < best {
			chosen = twinMaterialize(cur, m, n, lastR, lastC, 0)
			best, atRow, atCol, layers = price, len(rowTape), len(colTape), stage
		}
		// Continuing always uses the uncut chains. Every nonempty
		// matrix stays nonempty under invertible wrapping operations.
		if stage == depth || spent+links+2 >= best {
			break
		}
		if stage == 1 {
			cur = slices.Clone(a)
		}
		step := r.chain.steps(false)
		slices.Reverse(step)
		rowTape = append(rowTape, step...)
		colTape = append(colTape, c.chain.steps(true)...)
		twinRepeatInPlace(cur, n, r.chain, c.chain)
	}
	if chosen == nil {
		chosen = twinMaterialize(a, m, n, emptyR, emptyC, 0)
	} else {
		// For A = P1 P2 G Q2^T Q1^T the right side executes Q1^T
		// first and the left side executes P2 first.
		prefix := rowTape[:atRow]
		slices.Reverse(prefix)
		if atRow > 0 {
			v := make([]twinStep, 0, atRow+len(chosen.row))
			chosen.row = append(append(v, chosen.row...), prefix...)
		}
		if atCol > 0 {
			v := make([]twinStep, 0, atCol+len(chosen.col))
			chosen.col = append(append(v, colTape[:atCol]...), chosen.col...)
		}
	}
	mul, add := chosen.Operations()
	if mul+add != best {
		panic("orbit: repeated twin price mismatch")
	}
	return &TwinRepeatPlan{core: *chosen, layers: layers}, nil
}

// Reverse both orders so that all three possible source entries are
// still intact when the destination is overwritten.
func twinRepeatInPlace(a []int64, n int, r, c twinShape) {
	for u := len(r.order) - 1; u >= 0; u-- {
		i := r.order[u]
		for v := len(c.order) - 1; v >= 0; v-- {
			j := c.order[v]
			a[i*n+j] = twinResidual(a, n, i, j, r, c)
		}
	}
}

type twinRepeatLine struct {
	lo, hi               uint64
	count, first, second int
}

func (s *twinRepeatLine) add(j int, z uint64) {
	var carry uint64
	s.lo, carry = bits.Add64(s.lo, z, 0)
	s.hi += carry
	switch s.count {
	case 0:
		s.first = j
	case 1:
		s.second = j
	}
	s.count++
}

type twinRepeatAxis struct {
	chain, cut twinShape
	gain       int
	dropped    bool
}

// Sorting the low word before the high one is safe because compiler.sort
// is stable. Even abs(MinInt64) and a sum greater than 2^64 are exact.
func twinRepeatOrder(w *twinWords, a []int64, lines []twinRepeatLine, width, step, stride int) twinRepeatAxis {
	full := twinStar(len(lines))
	for i, s := range lines {
		w.keys[i] = s.lo
	}
	w.sort(full.order)
	for i, s := range lines {
		w.keys[i] = s.hi
	}
	w.sort(full.order)
	cut := twinShape{parent: slices.Clone(full.parent), negative: full.negative, order: full.order}
	out := twinRepeatAxis{chain: full, cut: cut}
	prev := -1
	for _, i := range full.order {
		if lines[i].count == 0 {
			continue
		}
		if prev >= 0 {
			pos, neg, vote := 0, 0, 0
			for j := range width {
				x, y := a[i*step+j*stride], a[prev*step+j*stride]
				if x != y {
					pos++
				}
				if x != -y {
					neg++
				}
				if x != -x && y != -y {
					if (x < 0) == (y < 0) {
						vote++
					} else {
						vote--
					}
				}
			}
			full.parent[i] = prev
			full.negative[i] = neg < pos || neg == pos && vote < 0
			if saved := lines[i].count - min(pos, neg); saved > 0 {
				cut.parent[i] = prev
				out.gain += 2*saved - 1
			} else {
				out.dropped = true
			}
		}
		prev = i
	}
	return out
}

// On an isolated complete two-by-two component all five forests of
// either axis are legal. Solve that local problem exactly. No edge
// connects a component to the rest, even on unstructured input.
func twinRepeatBlocks(a []int64, rows, cols []twinRepeatLine) (r, c twinShape, gain int) {
	var choices [5]twinShape
	for i, x := range rows {
		if x.count != 2 {
			continue
		}
		j, k := x.first, x.second
		y := cols[j]
		if y.count != 2 || cols[k].count != 2 || y.first != i {
			continue
		}
		h := y.second
		if rows[h].count != 2 || rows[h].first != j || rows[h].second != k {
			continue
		}
		if choices[0].parent == nil {
			for s := range choices {
				b := twinStar(2)
				if s != 0 {
					child := (s - 1) / 2
					b.parent[child] = 1 - child
					b.negative[child] = s%2 == 0
					b.order[0], b.order[1] = 1-child, child
				}
				choices[s] = b
			}
		}
		n := len(cols)
		block := [4]int64{a[i*n+j], a[i*n+k], a[h*n+j], a[h*n+k]}
		best, br, bc := 8, 0, 0
		for u, left := range choices {
			for v, right := range choices {
				price := 2*twinTerms(block[:], 2, 2, left, right) + left.links() + right.links()
				if price < best {
					best, br, bc = price, u, v
				}
			}
		}
		if best == 8 {
			continue
		}
		if gain == 0 {
			r, c = twinStar(len(rows)), twinStar(n)
		}
		gain += 8 - best
		twinRepeatPlace(r, choices[br], i, h)
		twinRepeatPlace(c, choices[bc], j, k)
	}
	return r, c, gain
}

// Vertices in distinct components occupy disjoint pairs of slots in
// the original identity order. Reorder only these two slots.
func twinRepeatPlace(t, b twinShape, i, j int) {
	ids := [2]int{i, j}
	for k, u := range ids {
		t.order[u] = ids[b.order[k]]
		if p := b.parent[k]; p >= 0 {
			t.parent[u] = ids[p]
			t.negative[u] = b.negative[k]
		}
	}
}
