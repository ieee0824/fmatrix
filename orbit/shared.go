package orbit

import "unsafe"

// SharedPlan is an immutable tree of signed column differences. Each
// nonunit product is computed just once per edge, group and magnitude.
// A group includes its own offset. Without offsets, all rows form
// one group for product reuse.
type SharedPlan struct {
	m, n, g                int
	send                   []transfer
	blocks                 []sharedBlock
	rows                   []int32
	runs                   []sharedRun
	targets                []int32
	products, biases, keep int
}

type sharedBlock struct {
	rowEnd, runEnd int32
}

// A run has one unsigned magnitude (stored as the corresponding int64
// bit pattern), one source column and zero or more signed row targets.
// bias is the sign of the offset or zero when there is no offset.
type sharedRun struct {
	magnitude   int64
	column, end int32
	bias        int8
}

type sharedBuilder struct {
	*compiler
	limit   int
	points  []sharedPoint
	streams sharedStreams
}

type sharedEdge struct {
	u, v, price int
	sign        int64
}

// CompileShared considers all column pairs, including the virtual
// root. The grouping convention is the same as CompileGroups.
//
// limit=0 uses a most frequent shift, breaking ties by the number
// of distinct unit neighbors. A positive limit fits each group
// exactly when its support, including the extra zero, fits the limit.
// Otherwise the same approximation applies. Without shifts, fitting
// is always exact. The total operation count is at most 4/3 of the
// minimum in this model. The product itself is always exact mod 2^64.
func CompileShared(a []int64, m, n int, labels []int, g, limit int, noSigns bool) (*SharedPlan, error) {
	if limit < 0 {
		return nil, ErrShape
	}
	w, err := prepare(a, m, n, labels, g, Options{Search: Exact, Objective: Arithmetic, NoSigns: noSigns})
	if err != nil {
		return nil, err
	}
	if g == 0 {
		w.rows = make([]int, m)
		for i := range w.rows {
			w.rows[i] = i * n
		}
		w.ends = []int{0, m}
	}
	b := sharedBuilder{compiler: w, limit: limit}
	return b.build(b.primShared()), nil
}

// Insertion order in Prim is parent before child. Keep this orientation
// for the refit and reverse it only when emitting subtree transfers.
func (b *sharedBuilder) primShared() []sharedEdge {
	best := make([]sharedEdge, b.n+1)
	for i := 1; i <= b.n; i++ {
		best[i].price = 4*b.m + 2
	}
	tree := make([]sharedEdge, 0, b.n)
	u := 0
	for len(tree) < b.n {
		k := 0
		for v := 1; v <= b.n; v++ {
			if best[v].price < 0 {
				continue
			}
			sign := int64(1)
			price := b.sharedPrice(u, v, 1)
			if u != 0 {
				if !b.opt.NoSigns && price > 0 {
					if neg := b.sharedPrice(u, v, -1); neg < price {
						sign, price = -1, neg
					}
				}
				price++ // transfer to a real parent
			}
			if price < best[v].price {
				best[v] = sharedEdge{u, v, price, sign}
			}
			if k == 0 || best[v].price < best[k].price {
				k = v
			}
		}
		tree = append(tree, best[k])
		best[k].price = -1
		u = k
	}
	return tree
}

func (b *sharedBuilder) sharedPrice(u, v int, sign int64) int {
	total := 0
	for j := range len(b.ends) - 1 {
		rows := b.rows[b.ends[j]:b.ends[j+1]]
		price, _ := b.fitShared(rows, u, v, sign, nil)
		total += price
	}
	return total
}

func (b *sharedBuilder) build(tree []sharedEdge) *SharedPlan {
	p := &SharedPlan{m: b.m, n: b.n, g: b.g}
	price := 0
	for i := len(tree) - 1; i >= 0; i-- {
		e := tree[i]
		price += e.price
		if e.u != 0 {
			p.send = append(p.send, transfer{int32(e.v - 1), int32(e.sign) * int32(e.u)})
		}
	}
	if b.g > 1 {
		p.rows = make([]int32, b.m)
		for i, base := range b.rows {
			p.rows[i] = int32(base / b.n)
		}
	}
	for j := range len(b.ends) - 1 {
		rows := b.rows[b.ends[j]:b.ends[j+1]]
		kept := 0
		for _, e := range tree {
			_, extra := b.fitShared(rows, e.u, e.v, e.sign, p)
			kept += extra
		}
		p.keep = max(p.keep, kept)
		p.blocks = append(p.blocks, sharedBlock{int32(b.ends[j+1]), int32(len(p.runs))})
	}
	mul, add := p.Operations()
	if mul+add != price {
		panic("orbit: shared price disagrees with emitted program")
	}
	return p
}

func sharedMagnitude(x uint64) uint64 {
	return min(x, -x)
}

// Fit a single group. The second radix sort both counts the actual
// products (including in approximation mode) and gives the final runs.
// The virtual row has coefficient -c in the histogram but +c in Mul.
func (b *sharedBuilder) fitShared(rows []int, u, v int, sign int64, p *SharedPlan) (price, kept int) {
	count := len(rows)
	for i, base := range rows {
		b.keys[i] = uint64(b.at(base, v) - sign*b.at(base, u))
	}
	var c uint64
	if b.g != 0 {
		b.keys[count] = 0
		count++
		c = b.chooseShared(count)
	}
	ids := b.modeIDs[:count]
	for i := range ids {
		b.keys[i] = sharedMagnitude(b.keys[i] - c)
		ids[i] = i
	}
	b.sort(ids)
	for i := 0; i < count; {
		mag := b.keys[ids[i]]
		j := i + 1
		for j < count && b.keys[ids[j]] == mag {
			j++
		}
		if mag != 0 {
			price += j - i
			if mag != 1 {
				price++
			}
			if p != nil {
				r := sharedRun{magnitude: int64(mag), column: int32(v - 1)}
				start := len(p.targets)
				for _, id := range ids[i:j] {
					if id == len(rows) {
						p.biases++
						r.bias = 1
						if int64(c) < 0 {
							r.bias = -1
						}
						continue
					}
					base := rows[id]
					row := int32(base/b.n + 1)
					if b.at(base, v)-sign*b.at(base, u)-int64(c) < 0 {
						row = -row
					}
					p.targets = append(p.targets, row)
				}
				r.end = int32(len(p.targets))
				if mag != 1 {
					p.products++
					if r.bias != 0 && len(p.targets) > start {
						kept++
					}
				}
				p.runs = append(p.runs, r)
			}
		}
		i = j
	}
	return price, kept
}

func (p *SharedPlan) Rows() int   { return p.m }
func (p *SharedPlan) Cols() int   { return p.n }
func (p *SharedPlan) Groups() int { return p.g }

// Operations counts scalar multiplications and add/subtract updates
// for one right-hand side. Copies and addressing are not charged.
func (p *SharedPlan) Operations() (products, adds int) {
	return p.products, p.biases + len(p.targets) + len(p.send)
}

// RetainedBytes includes the plan and backing arrays at capacity.
// It excludes construction scratch, worker memory and allocator overhead.
func (p *SharedPlan) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) +
		uint64(unsafe.Sizeof(transfer{}))*uint64(cap(p.send)) +
		uint64(unsafe.Sizeof(sharedBlock{}))*uint64(cap(p.blocks)) +
		uint64(unsafe.Sizeof(sharedRun{}))*uint64(cap(p.runs)) +
		4*uint64(cap(p.rows)+cap(p.targets))
}
