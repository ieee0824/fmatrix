package orbit

// CompileTwinPath fits two chains in order of the number of distinct
// nonzero magnitudes. It tries several sign assignments on each axis,
// and optimizes signs and cuts on the other. Both chains may break at
// the virtual root. The input need not have a matching factorization.
//
// The returned product is exact modulo 2^64. The operation count never
// exceeds twice the number of nonzero input entries. See
// docs/ORBIT_TWIN_PATH.md for damage bounds on ordered path families.
// Construction takes O(m*n) time and O(m+n) extra words (fixed bit width).
func CompileTwinPath(a []int64, m, n int) (*TwinPlan, error) {
	if !valid(m, n) || len(a) != m*n {
		return nil, ErrShape
	}
	// Reuse the axes used by TwinLower. Copies have the same class
	// count as their representatives. The two path orders below
	// include all physical indices, including copies and zeros.
	_, r, c := twinAxes(a, m, n)
	lower := twinLower(a, n, &r, &c)
	if lower == 0 {
		return twinMaterialize(a, m, n, twinStar(m), twinStar(n), lower), nil
	}
	rows, fullR := twinPathOrder(r, m)
	cols, fullC := twinPathOrder(c, n)
	var match []int
	if m == n && fullR && fullC {
		match = make([]int, m)
	}
	nonzero := twinPathCollect(a, n, &rows, &cols, match)
	price, fixed, pick := 2*nonzero, &rows, -1
	if price > lower {
		twinPathEvaluate(a, n, &rows, &cols)
		for mode := range twinPathChoices {
			if v := rows.fixedPrice(mode) + cols.bestPrice(mode); v < price {
				price, fixed, pick = v, &rows, mode
			}
			if v := cols.fixedPrice(mode) + rows.bestPrice(mode); v < price {
				price, fixed, pick = v, &cols, mode
			}
		}
	}

	var rt, ct twinShape
	switch {
	case price > lower && match != nil && twinPathClean(a, n, &rows, &cols, match, &rt, &ct):
		// Matching signed product with all depths 1..n. The class
		// bound is attained, so no further coordinate step is needed.
		price = 4*n - 2
	case pick < 0:
		rt, ct = twinStar(m), twinStar(n)
	case fixed == &rows:
		rt, ct = rows.fixedShape(pick), cols.bestShape(pick)
		if price > lower {
			price = ct.links() + twinPathRefit(a, n, 1, rt, ct)
		}
	default:
		rt, ct = rows.bestShape(pick), cols.fixedShape(pick)
		if price > lower {
			price = rt.links() + twinPathRefit(a, 1, n, ct, rt)
		}
	}
	p := twinMaterialize(a, m, n, rt, ct, lower)
	mul, add := p.Operations()
	if mul+add != price || price > 2*nonzero || price < lower {
		panic("orbit: twin path price mismatch")
	}
	return p, nil
}

const (
	twinPathPositive = iota
	twinPathPolarity
	twinPathAgreement
	twinPathChanges
	twinPathRoot
	twinPathChoices
)

type twinPathAxis struct {
	order []int
	votes []twinPathVotes
	costs [][twinPathChoices]twinPathCost
}

// The opposite axis may have more or fewer entries than this axis.
// Allocate the counting buckets by maximum observed depth, not size.
func twinPathOrder(axis twinAxis, size int) (twinPathAxis, bool) {
	depth := make([]int, size)
	maxDepth := 0
	for i, id := range axis.rep {
		depth[id] = axis.depth[i]
		maxDepth = max(maxDepth, depth[id])
	}
	for _, step := range axis.copies {
		id := int(step.src)
		depth[step.dst] = depth[max(id, -id)-1]
	}
	start := make([]int, maxDepth+1)
	for _, d := range depth {
		start[d]++
	}
	k := 0
	for i, count := range start {
		start[i] = k
		k += count
	}
	order := make([]int, size)
	for i, d := range depth {
		order[start[d]] = i
		start[d]++
	}
	full := true
	for i, id := range order {
		if depth[id] != i+1 {
			full = false
			break
		}
	}
	return twinPathAxis{order: order, votes: make([]twinPathVotes, size)}, full
}

type twinPathVotes struct {
	polarity, agreement, changes int32
}

// x and up are an adjacent pair along the voting axis. left and
// diagonal are the same pair one step earlier on the other axis.
// The exterior predecessor on either axis has value zero.
func (v *twinPathVotes) observe(x, up, left, diagonal int64) {
	if x != 0 && up != 0 {
		if (x < 0) == (up < 0) {
			v.polarity++
		} else {
			v.polarity--
		}
		if x != -x {
			if x == up {
				v.agreement++
			} else if x == -up {
				v.agreement--
			}
		}
	}
	if twinKey(x-up) != twinKey(left-diagonal) {
		v.changes--
	}
	if twinKey(x+up) != twinKey(left+diagonal) {
		v.changes++
	}
}

func (v twinPathVotes) negative(mode int) bool {
	switch mode {
	case twinPathPolarity:
		return v.polarity < 0
	case twinPathAgreement:
		return v.agreement < 0
	case twinPathChanges:
		return v.changes < 0
	default:
		return false
	}
}

// Scan one physical rectangle in path order, using only the preceding
// corners rather than allocating a permuted matrix or its differences.
func twinPathCollect(a []int64, n int, r, c *twinPathAxis, match []int) int {
	total := 0
	for i, row := range r.order {
		var left, diagonal int64
		first := -1
		for j, col := range c.order {
			x := a[row*n+col]
			if x != 0 {
				total++
			}
			var up int64
			if i != 0 {
				up = a[r.order[i-1]*n+col]
			}
			if match != nil && first < 0 && twinKey(x) != twinKey(up) {
				first = j
			}
			r.votes[row].observe(x, up, left, diagonal)
			c.votes[col].observe(x, left, up, diagonal)
			left, diagonal = x, up
		}
		if match != nil {
			match[i] = first
		}
	}
	return total
}

// On an undamaged pair of paths, the first change in magnitude
// from row i-1 to row i is the matched column. Ask the existing
// implicit 2-SAT solver to check the full mixed support, including
// signs. The parent indices here are positions in order, whereas
// twinShape stores physical indices.
func twinPathClean(a []int64, n int, r, c *twinPathAxis, match []int, rt, ct *twinShape) bool {
	seen := make([]bool, n)
	parent := make([]int, n)
	for i, j := range match {
		if j < 0 || seen[j] {
			return false
		}
		seen[j] = true
		parent[i] = i - 1
	}
	ar := twinAxis{rep: r.order, parent: parent, match: match}
	ac := twinAxis{rep: c.order, parent: parent}
	system := twinMakeSystem(a, n, &ar, &ac)
	neg, ok := system.solve()
	if !ok {
		return false
	}
	*rt, *ct = r.fixedShape(twinPathPositive), c.fixedShape(twinPathPositive)
	for i := 1; i < n; i++ {
		rt.negative[r.order[i]] = neg[i]
		ct.negative[c.order[i]] = neg[n+i]
	}
	return true
}
