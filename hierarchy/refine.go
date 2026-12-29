package hierarchy

import "math/rand/v2"

// A candidate starts with a half of all columns. If it is the
// correct half it stays a union of q-classes, each with m members.
type candidate struct {
	half, subset, order []int
	cost                int
}

func fresh(half, rows []int, rng *rand.Rand) candidate {
	order := make([]int, len(rows)-1)
	copy(order, rows[1:])
	rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	return candidate{half, half, order, 0}
}

// A class of exactly m elements is the goal. For each trial all
// frequencies must be multiples of m, and we retain one of the
// smallest groups. If the half is wrong, eligible groups have
// sizes divisible by b instead and m can never occur.
func (v view) refine(ref, m int, c *candidate, keys []ratio) {
	s := c.order[0]
	c.order = c.order[1:]
	c.cost += len(c.subset)
	counts := make(map[ratio]int, len(c.subset))
	for k, j := range c.subset {
		key := frac(v.get(ref, j), v.get(s, j))
		counts[key]++
		keys[k] = key
	}
	if len(counts) < 2 {
		return
	}
	lo := len(c.subset)
	var least ratio
	for _, key := range keys[:len(c.subset)] {
		count := counts[key]
		if count%m != 0 {
			return
		}
		if count < lo {
			lo = count
			least = key
		}
	}
	next := make([]int, 0, lo)
	for k, j := range c.subset {
		if keys[k] == least {
			next = append(next, j)
		}
	}
	c.subset = next
}

// Work on the less expensive candidate first, not the candidate
// with fewer trials. On a valid instance only one can succeed.
// A failed search is bounded by one pass over the peers per half.
func (v view) race(rows []int, m int, rng *rand.Rand, halves ...[]int) (half, seed []int) {
	var tries []candidate
	for _, part := range halves {
		tries = append(tries, fresh(part, rows, rng))
	}
	keys := make([]ratio, v.n/2)
	for {
		var c *candidate
		for k := range tries {
			t := &tries[k]
			if len(t.order) != 0 && (c == nil || t.cost < c.cost) {
				c = t
			}
		}
		if c == nil {
			return nil, nil
		}
		v.refine(rows[0], m, c, keys)
		if len(c.subset) == m {
			return c.half, c.subset
		}
	}
}

// Find either full heavy half, then orient it by shrinking both
// alternatives independently. Do not decide using the first minor.
func (v view) startRefine(all []int, m int, rng *rand.Rand) (half, seed []int) {
	for _, k := range rng.Perm(v.n - 1) {
		h := v.sweep(0, k+1, m, all)
		if len(h.heavy) == v.n/2 {
			return v.race(all, m, rng, h.heavy, complement(v.n, h.heavy))
		}
	}
	return nil, nil
}

func (v view) refinedIndices(b int, seed uint64) *branches {
	n, m := v.n, b/2
	all := serial(n)
	rng := rand.New(rand.NewPCG(seed, uint64(n)))
	u := v.transpose()
	var r, c, Q, P [2][]int
	c[0], Q[0] = v.startRefine(all, m, rng)
	if c[0] == nil {
		return nil
	}
	c[1] = complement(n, c[0])
	// In transposed order we start at physical column 0, which
	// need not belong to the first of the two oriented halves.
	k := 1
	if c[1][0] == 0 {
		k = 0
	}
	r[k], P[k] = u.startRefine(all, m, rng)
	if r[k] == nil {
		return nil
	}
	r[1-k] = complement(n, r[k])
	if r[0][0] != 0 {
		return nil
	}
	_, Q[1] = v.race(r[1], m, rng, c[1])
	_, P[1-k] = u.race(c[k], m, rng, r[1-k])
	if Q[1] == nil || P[1-k] == nil {
		return nil
	}

	var left, right, q, p [2][][]int
	for g := range 2 {
		left[g] = v.classes(r[g], Q[g], m, b)
		right[g] = u.classes(c[g], P[1-g], m, b)
		if left[g] == nil || right[g] == nil {
			return nil
		}
		q[g] = u.classes(c[g], left[g][0], b, m)
		p[1-g] = v.classes(r[1-g], right[g][0], b, m)
	}
	z := &branches{b: b}
	for g := range 2 {
		z.rows[g] = crossing(n, b, left[g], p[g])
		z.cols[g] = crossing(n, b, right[g], q[g])
		if z.rows[g] == nil || z.cols[g] == nil {
			return nil
		}
	}
	return z
}
