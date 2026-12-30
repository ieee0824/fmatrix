package factorgrid

import "unsafe"

// MergeRings is a fixed-order binary merge program. Each sum stores two
// operand IDs and no destination. Their order selects one of two circular
// buffers. Products are computed once and share space with later sums.
// A program owns its data and may outlive the tree that produced it.
type MergeRings struct {
	inputs, outputs, revAdds int
	layout                   MergeRingsLayout
	end                      ringCursor
	products                 []tapeProduct
	constants                []int64
	short                    []uint16
	long                     []uint32
	last                     []uint64
}

// MergeRingsLayout describes the construction direction. ByRows means the
// outputs in that direction are matrix columns. References counts the two
// IDs per sum and one per output. Products have their own operand table.
//
// Scratch excludes zero and the raw inputs. Live is a lower bound on
// Scratch: the joint peak of sums and products with all products preloaded.
// Left and Right are ring capacities. Sums with lifetimes up to Threshold
// go left. ProductOffset is relative to the start of Scratch.
type MergeRingsLayout struct {
	ByRows                       bool
	Sums, References, IndexBits  int
	Threshold, Left, Right       int
	Scratch, Live, ProductOffset int
}

// Rings packs the binary sums of p in linear planning time. It preserves
// the order of sums and the arithmetic counts in both directions. See
// docs/MERGE_RINGS.md for the capacity bound and its scope.
func (p *MergeTree) Rings() (*MergeRings, error) {
	if p == nil || p.Rows() == 0 || p.Cols() == 0 {
		return nil, ErrShape
	}
	a := unpackTape(&p.program)
	q := &MergeRings{
		inputs: a.inputs, outputs: len(a.roots), revAdds: p.program.revAdds,
		products:  make([]tapeProduct, len(a.products)),
		constants: make([]int64, len(p.program.constants)),
	}
	copy(q.constants, p.program.constants)
	q.layout.ByRows = p.reverse
	q.layout.Sums = len(a.gates)
	q.layout.References = 2*len(a.gates) + len(a.roots)
	plan := planRings(&a, &q.layout)
	if q.WorkLen() <= 1<<16 {
		q.layout.IndexBits = 16
		q.short = encodeRings[uint16](q, &a, plan)
	} else {
		q.layout.IndexBits = 32
		q.long = encodeRings[uint32](q, &a, plan)
	}
	return q, nil
}

func (p *MergeRings) Rows() int {
	if p.layout.ByRows {
		return p.inputs
	}
	return p.outputs
}

func (p *MergeRings) Cols() int {
	if p.layout.ByRows {
		return p.outputs
	}
	return p.inputs
}

func (p *MergeRings) Layout() MergeRingsLayout { return p.layout }
func (p *MergeRings) Stats() Stats             { return p.stats(false) }
func (p *MergeRings) TransposeStats() Stats    { return p.stats(true) }

// WorkLen is the minimum external buffer accepted at any positive width.
func (p *MergeRings) WorkLen() int { return 1 + p.inputs + p.layout.Scratch }

// WorkLenFor enables groups of four adjacent right-hand sides when possible.
// Supply only WorkLen for the scalar loop at any width.
func (p *MergeRings) WorkLenFor(width int) int {
	if width >= 4 {
		return 4 * p.WorkLen()
	}
	return p.WorkLen()
}

func (p *MergeRings) stats(tr bool) Stats {
	adds := p.layout.Sums
	if tr != p.layout.ByRows {
		adds = p.revAdds
	}
	return Stats{
		CoreRows: p.Rows(), CoreCols: p.Cols(), Additions: adds,
		Multiplies: len(p.products), Coefficients: len(p.constants),
		IndexBytes: 2*len(p.short) + 4*len(p.long) + 8*(len(p.products)+len(p.last)),
	}
}

func (p *MergeRings) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 2*uint64(cap(p.short)) + 4*uint64(cap(p.long)) +
		8*uint64(cap(p.products)+cap(p.constants)+cap(p.last))
}

type ringPlan struct {
	right []int // number of right writes through each prefix of sums
	order []int // products by increasing last use
	last  []int // logical read times, reused by the encoder
}

// Time 0 is the end of the product prologue. Sum i (one-based) is
// live on [i,last[i]). An output is read at time D+1.
func planRings(a *tapeGraph, z *MergeRingsLayout) ringPlan {
	base, m, d := 1+a.inputs, len(a.products), len(a.gates)
	start := base + m
	last := make([]int, start+d)
	for i, g := range a.gates {
		last[g.x], last[g.y] = i+1, i+1
	}
	for _, x := range a.roots {
		last[x] = d + 1
	}

	// Minimize b + count(lifetime > b), breaking ties toward larger b.
	bin := make([]int, d+2)
	for i, t := range last[start:] {
		bin[t-i-1]++
	}
	best, tail := d, d
	for b := 1; b <= d; b++ {
		tail -= bin[b]
		if b+tail <= best {
			best, z.Threshold = b+tail, b
		}
	}
	right := make([]int, d+1)
	for i, t := range last[start:] {
		right[i+1] = right[i]
		if t-i-1 > z.Threshold {
			right[i+1]++
		}
	}
	// Count writes to the same ring during each sum's lifetime.
	clear(bin)
	for i, t := range last[start:] {
		n := right[t-1] - right[i]
		if right[i+1] != right[i] {
			z.Right = max(z.Right, n)
		} else {
			z.Left = max(z.Left, t-i-1-n)
		}
		bin[t]++
	}
	for _, t := range last[base:start] {
		bin[t]++
	}
	live := m
	z.Live = m
	for t := 1; t <= d; t++ {
		live += 1 - bin[t]
		z.Live = max(z.Live, live)
	}

	// A preloaded product cannot remain at a slot already touched by
	// any sum. Bucket products by release time for the initial placement.
	clear(bin)
	for _, t := range last[base:start] {
		bin[t]++
	}
	z.Scratch = max(m, z.Left+z.Right)
	for t := 1; t <= d+1; t++ {
		bin[t] += bin[t-1]
		if t <= d {
			touched := min(z.Left, t-right[t]) + min(z.Right, right[t])
			z.Scratch = max(z.Scratch, m-bin[t]+touched)
		}
	}
	order := make([]int, m)
	for i := m - 1; i >= 0; i-- {
		t := last[base+i]
		bin[t]--
		order[bin[t]] = i
	}
	return ringPlan{right: right, order: order, last: last}
}

// First-touch order grows from both ends toward the middle. Leave the
// earliest Scratch-M slots blank. The remaining M slots are contiguous.
func (p *MergeRings) preload(a *tapeGraph, plan ringPlan, addr []uint32) {
	z := &p.layout
	base := 1 + p.inputs
	blank := z.Scratch - len(a.products)
	j := 0
	place := func(slot int) {
		if blank > 0 {
			blank--
			if slot < z.Left {
				z.ProductOffset++
			}
			return
		}
		id := plan.order[j]
		j++
		addr[base+id] = uint32(base + slot)
		p.products[slot-z.ProductOffset] = a.products[id]
	}
	for i, r := range plan.right[:z.Sums] {
		if plan.right[i+1] != r {
			if r < z.Right {
				place(z.Scratch - 1 - r)
			}
		} else if i-r < z.Left {
			place(i - r)
		}
	}
	for slot := z.Left; slot < z.Scratch-z.Right; slot++ {
		place(slot)
	}
}

// Track the last occurrence of each logical value, never of each slot.
// Distinct logical sums can share a slot and need separate reverse writes.
func encodeRings[T tapeIndex](p *MergeRings, a *tapeGraph, plan ringPlan) []T {
	base, m := 1+p.inputs, len(p.products)
	last := plan.last
	clear(last)
	addr := make([]uint32, len(last))
	for i := range base {
		addr[i] = uint32(i)
	}
	p.preload(a, plan, addr)
	for i, v := range p.products {
		last[v.src] = i + 1
	}
	refs := make([]T, p.layout.References)
	span := p.span()
	for i, g := range a.gates {
		x, y := g.x, g.y
		// The two inputs have disjoint nonempty support and are live
		// together, so physical equality is impossible.
		if (addr[x] > addr[y]) != (plan.right[i] != plan.right[i+1]) {
			x, y = y, x
		}
		refs[2*i], refs[2*i+1] = T(addr[x]), T(addr[y])
		last[x], last[y] = m+2*i+1, m+2*i+2
		addr[base+m+i] = p.end.next(addr[x], addr[y], span)
	}
	for i, x := range a.roots {
		j := 2*len(a.gates) + i
		refs[j] = T(addr[x])
		last[x] = m + j + 1
	}
	p.last = make([]uint64, (m+len(refs)+63)/64)
	for _, t := range last[1:] {
		if t != 0 {
			p.last[(t-1)>>6] |= uint64(1) << (uint(t-1) & 63)
		}
	}
	return refs
}
