package factorgrid

// MergeByteRunStats prices the index payload of a MergeRunTape for a
// fixed tree, construction order and arity limit. LowerBound is a
// certificate for this class only. IndexBytes-LowerBound is at most 20.
// Dual reports use of the budget relaxation at the 16-bit slot limit.
type MergeByteRunStats struct {
	IndexBytes, LowerBound      int
	IndexBits, References, Runs int
	Widest, Expanded, Skipped   int
	Dual                        bool
}

// Exact reports whether the lower bound certifies optimality. A gap
// does not imply that a smaller tape exists.
func (s MergeByteRunStats) Exact() bool {
	return s.IndexBytes > 0 && s.IndexBytes == s.LowerBound
}

// ByteRunTape minimizes index bytes at fixed reference width, including
// the rounded last-use bitmap. At a width change it returns a certified
// additive gap of at most 20 bytes. As for RunTape, maxTerms=0 imposes
// no arity limit. See docs/MERGE_RUN_PRICE.md.
func (p *MergeTree) ByteRunTape(maxTerms int) (*MergeTape, MergeByteRunStats, error) {
	if p == nil || p.Rows() == 0 || p.Cols() == 0 || maxTerms < 0 {
		return nil, MergeByteRunStats{}, ErrShape
	}
	if maxTerms == 0 {
		maxTerms = linearMax
	}
	a := unpackTape(&p.program)
	b := newByteRunModel(a.capacities(maxTerms), a.inputs, len(a.products), len(a.gates))
	path, lower, dual := b.choose()
	v := b.measure(path)
	runs := make([]tapeRun, 0, v.runs)
	for i, d := range path {
		k := int32(runArity(b.cap[i], int(d)))
		if len(runs) == 0 || k != runs[len(runs)-1].arity {
			runs = append(runs, tapeRun{arity: k})
		}
		runs[len(runs)-1].end = int32(i + 1)
	}

	// Use the same expansion order and interpreter as a priced RunTape.
	s := MergeRunStats{Expanded: b.expand - v.loss}
	t := a.runStream(runs, &s, 0)
	q := p.packTape(&a, t, MergeTapeLayout{Mode: MergeRunTape, Runs: len(runs)})
	q.runs = runs
	z := MergeByteRunStats{
		IndexBytes: q.Stats().IndexBytes, LowerBound: lower, Dual: dual,
		IndexBits: q.layout.IndexBits, References: len(t.refs), Runs: len(runs),
		Widest: s.Widest, Expanded: s.Expanded, Skipped: s.Skipped,
	}
	if z.IndexBits != 8*b.width(v) || z.References != b.base+v.loss+v.rolled ||
		z.IndexBytes != b.bytes(v, b.width(v)) || lower > z.IndexBytes || z.IndexBytes-lower > 20 {
		panic("byte runs: inconsistent price or certificate")
	}
	return q, z, nil
}

// RunArities recovers the number of terms in each construction output
// of a MergeRunTape. dst has Rows entries, or Cols for a tree built with
// ByRows. An empty output may use either zero terms or one zero reference.
func (p *MergeTape) RunArities(dst []int) error {
	if p == nil || p.layout.Mode != MergeRunTape || len(dst) != p.outputs {
		return ErrShape
	}
	i := 0
	for _, r := range p.runs {
		for ; i < int(r.end); i++ {
			dst[i] = int(r.arity)
		}
	}
	return nil
}

// Starting from full expansion, loss counts gates kept instead of
// inlined and rolled counts empty rows reading slot zero. Both add a
// reference, but only loss affects the slot width.
type byteRunModel struct {
	cap                            []int
	products, expand, base, budget int
}

type byteRunCount struct{ loss, rolled, runs int }

func newByteRunModel(capacity []int, inputs, products, gates int) byteRunModel {
	b := byteRunModel{cap: capacity, products: products, base: 2*gates + len(capacity)}
	for _, c := range capacity {
		if c == 0 {
			b.base--
		} else {
			b.expand += c - 1
		}
	}
	b.base -= b.expand
	b.budget = 65535 - inputs - products - (gates - b.expand)
	return b
}

// The code d is the number of extra references on this row. For a
// fixed capacity this conversion also maps a permitted arity back to d.
func runArity(c, d int) int {
	if c == 0 {
		return d
	}
	return c - d
}

func runChoices(c, limit int) int {
	if c == 0 {
		return 2
	}
	return min(c, limit+1)
}

func (b byteRunModel) measure(path []byte) byteRunCount {
	var v byteRunCount
	prev := -1
	for i, d := range path {
		c := b.cap[i]
		k := runArity(c, int(d))
		if c == 0 {
			v.rolled += int(d)
		} else {
			v.loss += int(d)
		}
		if k != prev {
			v.runs++
		}
		prev = k
	}
	return v
}

func (b byteRunModel) width(v byteRunCount) int {
	if v.loss <= b.budget {
		return 2
	}
	return 4
}

func (b byteRunModel) bytes(v byteRunCount, w int) int {
	r := b.base + v.loss + v.rolled
	return w*r + 8*(b.products+v.runs+(b.products+r+63)/64)
}

// An arity change can create at most two run headers. Any loss of
// 16 or more bytes on a single row can therefore be removed for free.
// The short-width relaxation also bounds each loss by the total budget.
func (b byteRunModel) choose() (path []byte, lower int, dual bool) {
	path = make([]byte, len(b.cap))
	if b.budget < 0 {
		b.fixed(path, 4, 3)
		return path, b.bytes(b.measure(path), 4), false
	}
	limit := min(7, b.budget)
	b.fixed(path, 2, limit)
	v := b.measure(path)
	short := b.bytes(v, 2)
	if v.loss <= b.budget {
		// With limit >= 3 the short relaxation contains an optimal
		// wide solution. A tighter per-row budget may exclude it:
		// a feasible short optimum can then lose to a wide tape.
		if limit < 3 {
			other := make([]byte, len(path))
			b.fixed(other, 4, 3)
			u := b.measure(other)
			if actual := b.bytes(u, b.width(u)); actual < short {
				return other, actual, false
			}
		}
		return path, short, false
	}

	// The best wide price need not be restricted to loss > budget:
	// on the other side of the threshold the true price only improves.
	b.fixed(path, 4, 3)
	v = b.measure(path)
	wide := b.bytes(v, 4)
	if actual := b.bytes(v, b.width(v)); actual <= short {
		return path, actual, false
	}
	bound := b.crossing(path, limit)
	return path, min(wide, max(short, bound)), true
}
