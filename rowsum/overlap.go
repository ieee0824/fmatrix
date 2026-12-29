package rowsum

// A view of all incidences grouped by one endpoint. The second pass in
// adjacent builds each neighbourhood in increasing opposite-vertex order.
type neighbours struct {
	offset, to []int
}

func (p neighbours) at(i int) []int { return p.to[p.offset[i]:p.offset[i+1]] }

func (p *neighbours) prepare() int64 {
	var wedges int64
	offset := 0
	for i, d := range p.offset {
		wedges += int64(d) * (int64(d) - 1) / 2
		offset += d
		p.offset[i] = offset
	}
	return wedges
}

// The diagram is transposed only if that reduces the number of pairs
// scanned. This wrapper is for residuals with no isolated vertices.
func adjacent(a relation, left int64) (rows, atoms neighbours, rev bool, wedges int64, ok bool) {
	rows.offset = make([]int, a.rows+1)
	atoms.offset = make([]int, a.cols+1)
	for _, e := range a.edges {
		rows.offset[e.row]++
		atoms.offset[e.col]++
	}
	r, c := rows.prepare(), atoms.prepare()
	if min(r, c) > left {
		return
	}
	rev = r < c
	if rev {
		rows, atoms = atoms, rows
	}
	rows.to = make([]int, len(a.edges))
	atoms.to = make([]int, len(a.edges))
	for _, e := range a.edges {
		y, x := e.row, e.col
		if rev {
			y, x = x, y
		}
		atoms.offset[x]--
		atoms.to[atoms.offset[x]] = y
	}
	for x := len(atoms.offset) - 2; x >= 0; x-- {
		for _, y := range atoms.at(x) {
			rows.offset[y]--
			rows.to[rows.offset[y]] = x
		}
	}
	return rows, atoms, rev, min(r, c), true
}

// sizes[x] bounds the size of any previously available block containing
// atom x in this row, including a free singleton. Fill each block up to
// its smallest remaining capacity, taking smallest capacities first.
// The histogram is returned clear for the next call.
func blockBound(row, sizes, hist []int) int {
	for _, x := range row {
		hist[sizes[x]]++
	}
	space, groups := 0, 0
	for d := 1; d <= len(row); d++ {
		n := hist[d]
		hist[d] = 0
		for n > space {
			groups++
			space += d
		}
		space -= n
	}
	return max(0, groups-1)
}

type group struct {
	root, size, visit int
	name              id
}

// One active row at a time. Work is linear in the sizes of the sets
// visited, including rejected overlaps. IDs are shared between rows.
type groups struct {
	g       []group
	names   map[pair]id
	scratch []id
	c       circuit
}

func (p *groups) merge(set []int, stamp int) bool {
	p.scratch = p.scratch[:0]
	total := 0
	for _, x := range set {
		root := &p.g[p.g[x].root]
		if root.visit != stamp {
			root.visit = stamp
			total += root.size
			p.scratch = append(p.scratch, root.name)
		}
	}
	// A crossing set cuts at least one current group in two.
	if total != len(set) {
		return false
	}
	if len(p.scratch) <= 1 {
		return true
	}
	name := p.scratch[0]
	for _, other := range p.scratch[1:] {
		k := pair{name, other}
		v, ok := p.names[k]
		if !ok {
			v = p.c.add(name, other)
			p.names[k] = v
		}
		name = v
	}
	parent := set[0]
	for _, x := range set {
		p.g[x].root = parent
	}
	p.g[parent].name = name
	p.g[parent].size = len(set)
	return true
}

// For a fixed row, list every intersection with another row in
// ascending size, breaking ties deterministically. Try every union of
// intact groups; the final request (this entire row) always succeeds.
// In parallel bound new gates charged to a row in both row orders.
func sweep(rows, atoms neighbours) (circuit, bool) {
	m, k := len(rows.offset)-1, len(atoms.offset)-1
	p := groups{g: make([]group, k), names: make(map[pair]id), c: start(m, k)}
	type request struct{ head, size, next int }
	type item struct{ atom, next int }
	common := make([]request, m)
	bySize := make([]int, k+1)
	prior := make([]int, k)
	later := make([]int, k)
	var pool []item
	var touched, set []int
	laminar := true
	var lb1, lb2 int
	for y := range m {
		row := rows.at(y)
		if len(row) == 0 {
			continue
		}
		pool = pool[:0]
		touched = touched[:0]
		for j := len(row) - 1; j >= 0; j-- {
			x := row[j]
			p.g[x] = group{root: x, size: 1, name: id(x + 1)}
			prior[x], later[x] = 1, 1
			for _, z := range atoms.at(x) {
				if y == z {
					continue
				}
				r := &common[z]
				if r.head == 0 {
					touched = append(touched, z)
				}
				pool = append(pool, item{x, r.head})
				r.head = len(pool)
				r.size++
			}
		}
		for _, z := range touched {
			r := &common[z]
			if r.size >= 2 {
				r.next = bySize[r.size]
				bySize[r.size] = z + 1
			}
		}

		for d := 2; d <= len(row); d++ {
			for z := bySize[d]; z != 0; z = common[z-1].next {
				limit := prior
				if z-1 > y {
					limit = later
				}
				set = set[:0]
				for link := common[z-1].head; link != 0; link = pool[link-1].next {
					x := pool[link-1].atom
					set = append(set, x)
					limit[x] = d
				}
				if !p.merge(set, z) {
					laminar = false
				}
			}
			bySize[d] = 0
		}
		for _, z := range touched {
			common[z] = request{}
		}
		p.merge(row, y+1)
		p.c.out[y] = p.g[row[0]].name
		lb1 += blockBound(row, prior, bySize)
		lb2 += blockBound(row, later, bySize)
	}
	p.c.lower = max(lb1, lb2)
	return p.c, laminar
}
