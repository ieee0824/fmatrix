package factorgrid

// The colexicographic rank of an r-subset with sorted elements x_i
// (zero based) is sum C(x_i,i+1). No k-bit integer is required.
type binomial struct {
	k, r int
	tab  []int
}

func (b binomial) at(i, j int) int {
	if j < 0 || j > i {
		return 0
	}
	return b.tab[i*(b.r+1)+j]
}

// Reject before allocating a large Pascal table on a near miss.
// The input has at least n*n addressable entries, and k<=n.
// r>=2 implies k*(k-1)/2<=n. For r=1 the table has two columns.
func combinations(k, r, n int) (binomial, bool) {
	if r < 1 || r > k/2 || k > n || r >= 2 && k*(k-1)/2 > n {
		return binomial{}, false
	}
	b := binomial{k, r, make([]int, (k+1)*(r+1))}
	for i := 0; i <= k; i++ {
		b.tab[i*(r+1)] = 1
		for j := 1; j <= min(i, r); j++ {
			a := b.at(i-1, j-1) + b.at(i-1, j)
			if a > n {
				return binomial{}, false
			}
			b.tab[i*(r+1)+j] = a
		}
	}
	return b, b.at(k, r) == n
}

// Recover the sizes of the ground set and its selected subsets
// from the distinct minimum-set counts, not from n alone.
func layerShape(p pairing) (binomial, bool) {
	n := len(p.rr)
	hist := make([]int, n+1)
	for _, a := range p.count {
		hist[a]++
	}
	if hist[n] != 1 || hist[0] != 0 {
		return binomial{}, false
	}
	r, degree := 0, 0
	for i := n - 1; i > 0; i-- {
		if hist[i] != 0 {
			r++
			if r == 1 {
				degree = hist[i]
			}
		}
	}
	if r == 0 || degree%r != 0 {
		return binomial{}, false
	}
	k := r + degree/r
	b, ok := combinations(k, r, n)
	if !ok {
		return binomial{}, false
	}
	for h := range r + 1 {
		q := b.at(k-2*h, r-h)
		if hist[q] != b.at(r, h)*b.at(k-r, h) {
			return binomial{}, false
		}
	}
	return b, true
}

// Given a row x adjacent to the origin, read the difference
// d(x,y)-d(0,y) from the extreme ratios on its columns.
func (p pairing) delta(v view, x, y int) int {
	i := p.rr[x]
	z := v.ratio(i, p.cc[y])
	if z.cmp(p.low[x]) == 0 {
		return -1
	}
	if z.cmp(v.ratio(i, p.cc[0])) == 0 {
		return 1
	}
	return 0
}

// layerReader keeps the Hamming radii separate from how they were
// measured. delta(x,y) is distance(x,y)-distance(0,y) when x is
// an immediate neighbor of zero.
type layerReader struct {
	radius []int
	delta  func(x, y int) int
}

func (p pairing) identify(v view, b binomial) (rank, dist []int, neighbor int, ok bool) {
	radius := make([]int, len(p.rr))
	for i, c := range p.count {
		h := 0
		for h <= b.r && b.at(b.k-2*h, b.r-h) != c {
			h++
		}
		if h > b.r {
			return nil, nil, 0, false
		}
		radius[i] = h
	}
	s := layerReader{radius, func(x, y int) int { return p.delta(v, x, y) }}
	return s.identify(b)
}

// Neighbors of the origin drop one point a and add a point b.
// The neighbors sharing exactly one endpoint with a fixed exchange
// split into two cliques. Those exchanges form a spanning tree of
// the k points. Equality of the clique sizes permits complementation.
func (p layerReader) exchanges(b binomial) (int, []int, []int, bool) {
	pivot := -1
	var l, r []int
	for i, z := range p.radius {
		if z != 1 {
			continue
		}
		if pivot < 0 {
			pivot = i
			continue
		}
		if p.delta(pivot, i) != 0 {
			continue
		}
		if len(l) == 0 || p.delta(l[0], i) == 0 {
			l = append(l, i)
		} else {
			r = append(r, i)
		}
	}
	if len(l) > len(r) {
		l, r = r, l
	}
	return pivot, l, r, pivot >= 0 && len(l) == b.r-1 && len(r) == b.k-b.r-1
}

// Integrate membership differences along the exchange tree.
// Every vertex gets an integer colex rank. Final verification of
// the represented matrix is a separate, mandatory step.
func (p layerReader) identify(b binomial) (rank, dist []int, neighbor int, ok bool) {
	n := len(p.radius)
	rank, dist = make([]int, n), make([]int, n)
	if b.r == 1 {
		for i := 1; i < n; i++ {
			rank[i], dist[i] = i, 1
		}
		return rank, dist, 1, true
	}
	pivot, left, right, valid := p.exchanges(b)
	if !valid {
		return nil, nil, 0, false
	}
	used := make([]bool, n)
	z := make([]int, b.k)
	for y := range n {
		z[0] = 0
		z[b.r] = -p.delta(pivot, y)
		for i, x := range left {
			z[i+1] = z[b.r] + p.delta(x, y)
		}
		for i, x := range right {
			z[i+b.r+1] = -p.delta(x, y)
		}
		low := 0
		for _, u := range z {
			low = min(low, u)
		}
		t, h, id := 0, 0, 0
		for i, u := range z {
			if u == low {
				continue
			}
			t++
			if t > b.r || u != low+1 {
				return nil, nil, 0, false
			}
			if i >= b.r {
				h++
			}
			id += b.at(i, t)
		}
		if t != b.r || used[id] || p.radius[y] != h {
			return nil, nil, 0, false
		}
		rank[y], dist[y], used[id] = id, h, true
	}
	return rank, dist, pivot, true
}
