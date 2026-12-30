package factorgrid

import "unsafe"

// MergeBorrow is a square first-use program. A cell of the operand can
// hold a temporary until its output is finalized. The program owns its
// data and can be reused after the source tree has been discarded.
type MergeBorrow struct {
	n, work       int
	adds, revAdds int
	reverse       bool
	layout        MergeBorrowLayout
	code, coeff   []uint32
	constants     []int64
	moves         []borrowMove
}

// MergeBorrowLayout counts in the orientation used to build the tree.
// Active counts used inputs. Shared and SharedProducts count saved sums
// and scaled leaves. Live is their joint peak across output boundaries.
// Pending excludes the local accumulator. Moves counts initial copies
// per column. Neither Live nor Pending needs a separate allocation.
type MergeBorrowLayout struct {
	Active, Shared, SharedProducts int
	Live, Pending, Moves, Actions  int
}

type borrowMove struct{ from, to uint32 }

// A read uses 28 bits for a compacted slot. Scale consumes the next
// coefficient index. Keep on a scaled read also saves the product.
// Without Scale, Keep marks a sum definition or the end of a row.
const (
	borrowAdd   uint32 = 1 << 28
	borrowLast  uint32 = 1 << 29
	borrowScale uint32 = 1 << 30
	borrowKeep  uint32 = 1 << 31
	borrowSlot         = borrowAdd - 1
	borrowSave         = borrowKeep
	borrowOut          = borrowKeep | borrowLast
	borrowZero         = borrowOut | borrowAdd
)

// Borrow fixes natural output order in the construction orientation.
// It requires a nonempty square shape. Each product and shared sum is
// evaluated at its first direct use. See docs/MERGE_BORROW.md for the
// storage model and the scope of the optimality claim.
func (p *MergeTree) Borrow() (*MergeBorrow, error) {
	if p == nil || p.Rows() == 0 || p.Rows() != p.Cols() {
		return nil, ErrShape
	}
	a := unpackTape(&p.program)
	f := firstOrder(&a)
	q := &MergeBorrow{
		n: a.inputs, reverse: p.reverse, adds: p.program.adds, revAdds: p.program.revAdds,
		constants: make([]int64, len(p.program.constants)),
		coeff:     make([]uint32, 0, len(a.products)),
	}
	copy(q.constants, p.program.constants)
	last := q.order(f, a.products)
	q.pack(f, a.products, last)
	return q, nil
}

func (p *MergeBorrow) Rows() int                 { return p.n }
func (p *MergeBorrow) Cols() int                 { return p.n }
func (p *MergeBorrow) Layout() MergeBorrowLayout { return p.layout }
func (p *MergeBorrow) Stats() Stats              { return p.stats(false) }
func (p *MergeBorrow) TransposeStats() Stats     { return p.stats(true) }

// WorkLen is the exact minimum number of external int64 words in the
// fixed first-use model, at any positive width. It can be zero.
func (p *MergeBorrow) WorkLen() int { return p.work }

func (p *MergeBorrow) stats(tr bool) Stats {
	adds := p.adds
	if p.reverse != tr {
		adds = p.revAdds
	}
	return Stats{
		CoreRows: p.n, CoreCols: p.n, Additions: adds, Multiplies: len(p.coeff),
		Coefficients: len(p.constants), IndexBytes: 4*(len(p.code)+len(p.coeff)) + 8*len(p.moves),
	}
}

func (p *MergeBorrow) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 4*uint64(cap(p.code)+cap(p.coeff)) +
		8*uint64(cap(p.constants)+cap(p.moves))
}

// order adds raw inputs to the live set. A product reads its input only
// when defined, never at a later reuse. As different direct consumers
// cannot occur in one output, the row number identifies the final read.
func (p *MergeBorrow) order(f firstForest, products []tapeProduct) []int {
	last := make([]int, p.n)
	for i, v := range products {
		k := v.src - 1
		last[k] = max(last[k], f.rows[i].when)
	}
	for _, v := range f.rows[f.products:] {
		for _, c := range f.children[v.lo:v.hi] {
			if c.kind == firstAtom {
				last[c.index] = max(last[c.index], v.when)
			}
		}
	}
	for _, t := range last {
		if t != 0 {
			p.layout.Active++
		}
	}
	firstOutput := f.products + f.named
	live := p.layout.Active
	p.layout.Shared = f.named
	p.layout.Actions = p.adds + f.named + p.n
	for i := f.products; i < len(f.rows); i++ {
		v := &f.rows[i]
		cut, delta := v.lo, 0
		for j := v.lo; j < v.hi; j++ {
			c := f.children[j]
			change := 0
			switch c.kind {
			case firstLast:
				change = -1
			case firstSave:
				change = f.rows[c.index].delta
			case firstAtom, firstScale:
				k := c.index
				if c.kind == firstScale {
					change = f.rows[c.index].delta // product retained after this use
					k = int(products[c.index].src) - 1
				}
				if last[k] == v.when {
					change--
				}
			}
			delta += change
			if change < 0 {
				f.children[cut], f.children[j] = c, f.children[cut]
				cut++
			}
		}
		if i < firstOutput {
			v.delta = delta + 1 // save the completed sum
			continue
		}
		if v.lo != v.hi {
			p.layout.Actions++
		}
		live += delta
		p.work = max(p.work, live-(p.n-v.when))
	}
	return last
}

// Place active inputs in a dense prefix. Physical input i starts at
// logical slot work+n-1-i. Only inputs outside the prefix must move.
// Each target is either an external slot or an unused physical input.
func (p *MergeBorrow) initial(last, position, saved []int) {
	total, hole := p.work+p.n, 0
	for i, t := range last {
		if t == 0 {
			continue
		}
		k := total - 1 - i
		if k >= len(saved) {
			for hole >= p.work && last[total-1-hole] != 0 {
				hole++
			}
			k = hole
			hole++
			p.moves = append(p.moves, borrowMove{uint32(i), uint32(k)})
		}
		position[i], saved[k] = k, i
	}
	p.layout.Moves = len(p.moves)
}

// A single simulation resolves slot indices after all tail swaps. The
// operand and the work array need no run-time address or liveness table.
func (p *MergeBorrow) pack(f firstForest, products []tapeProduct, last []int) {
	z := &p.layout
	p.code = make([]uint32, 0, z.Actions)
	position := make([]int, p.n+f.products+f.named)
	saved := make([]int, z.Active, len(position))
	p.initial(last, position, saved)
	push := func(id int) {
		position[id] = len(saved)
		saved = append(saved, id)
	}
	raw, row, depth := z.Active, 0, 0
	f.walk(func(c byte, i int) {
		var op uint32
		if c&firstAdd != 0 {
			op = borrowAdd
		}
		kind := c & 7
		switch kind {
		case firstOut:
			op |= borrowOut
			if c != firstZero {
				depth--
			}
			if depth != 0 {
				panic("borrow: unfinished output")
			}
			row++
			z.Live = max(z.Live, len(saved)-raw)
		case firstSave:
			op |= borrowSave
			if op&borrowAdd != 0 {
				depth--
			}
			push(p.n + i)
		default:
			id := p.n + i
			if kind == firstAtom {
				id = i
			}
			if kind == firstScale {
				v := products[i]
				id = int(v.src) - 1
				op |= borrowScale
				p.coeff = append(p.coeff, v.coefficient)
			}
			k := position[id]
			op |= uint32(k)
			if kind == firstLast || id < p.n && last[id] == row+1 {
				op |= borrowLast
				if id < p.n {
					raw--
				}
				end := len(saved) - 1
				saved[k] = saved[end]
				position[saved[k]] = k
				saved = saved[:end]
			}
			if kind == firstScale && f.rows[i].delta != 0 {
				op |= borrowKeep
				z.SharedProducts++
				push(p.n + i)
			}
			if op&borrowAdd == 0 {
				depth++
				z.Pending = max(z.Pending, depth-1)
			}
		}
		if len(saved)+max(0, depth-1) > p.work+p.n-row {
			panic("borrow: boundary capacity exceeded")
		}
		p.code = append(p.code, op)
	})
	if len(saved) != 0 || raw != 0 || row != p.n || len(p.code) != z.Actions || len(p.coeff) != f.products {
		panic("borrow: invalid program length")
	}
}
