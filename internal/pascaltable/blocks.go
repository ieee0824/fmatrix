package pascaltable

// Block reads a prefix of a layer in Build4. It may pick a different
// occurrence of the same list than Run. The first block has Depth=0 and
// Add=-1. For each following block set high[Depth] to high[Depth-1]+b[Add].
// Width low columns remain, from which Weight are to be selected.
type Block struct {
	Base, Count               uint64
	Width, Weight, Depth, Add int
}

func (q Block) Level() int    { return min(q.Weight, q.Width-q.Weight) }
func (q Block) Reverse() bool { return q.Weight > q.Width-q.Weight }

// Blocks describes all output accesses without constructing full masks.
// A descent through a right child prepends exactly one high column to the
// next stack prefix. Its first leaf only takes left children from there.
// Any further right child updates a deeper stack entry.
func (p *Plan) Blocks(yield func(Block) bool) bool {
	if p == nil || yield == nil {
		return false
	}
	var starts [32]uint64
	cursor := p.point.Words
	for i := 1; i < len(starts) && p.point.End[i] != 0; i++ {
		cursor -= choose(i+int(p.point.End[i])-1, i)
		if i == 1 {
			cursor--
		}
		starts[i] = cursor
	}
	return p.blocks(p.n, p.k, -1, &starts, yield)
}

func (p *Plan) blocks(n, k, x int, starts *[32]uint64, yield func(Block) bool) bool {
	level := min(k, n-k)
	if level == 0 || n-level <= int(p.point.End[level]) {
		return yield(Block{Base: starts[level], Count: choose(n, k), Width: n, Weight: k, Depth: p.k - k, Add: x})
	}
	return p.blocks(n-1, k, x, starts, yield) && p.blocks(n-1, k-1, n-1, starts, yield)
}

// MulStack4 evaluates the prefix schedule with caller-owned output and
// table, using bounded arrays for high sums, pivot sums and column sums.
// First add the sum of the fixed high columns. A forward prefix needs
// its layer's pivots back. Its reverse complement instead needs the sum
// of the low columns minus the pivots. A singleton uses no data address.
func (p *Plan) MulStack4(dst []int32, b []int8, w [][4]int16) bool {
	if p == nil || uint64(len(dst)) != 4*choose(p.n, p.k) || !p.Build4(w, b) {
		return false
	}
	var high, prefix [64][4]int16
	var pivot [32][4]int16
	for i := range p.n {
		for j := range 4 {
			prefix[i+1][j] = prefix[i][j] + int16(b[4*i+j])
		}
	}
	for i := 2; i < len(pivot) && p.point.End[i] != 0; i++ {
		y := i + int(p.point.End[i]) - 1
		for j := range 4 {
			pivot[i][j] = pivot[i-1][j] + int16(b[4*y+j])
		}
	}
	at := 0
	ok := p.Blocks(func(q Block) bool {
		if q.Depth > 0 {
			for j := range 4 {
				high[q.Depth][j] = high[q.Depth-1][j] + int16(b[4*q.Add+j])
			}
		}
		level := q.Level()
		offset := high[q.Depth]
		sign, pos := 1, int(q.Base)
		if q.Reverse() {
			sign = -1
			pos += int(q.Count) - 1
			for j := range 4 {
				offset[j] += prefix[q.Width][j] - pivot[level][j]
			}
		} else {
			for j := range 4 {
				offset[j] += pivot[level][j]
			}
		}
		if level == 0 {
			for j := range 4 {
				dst[at+j] = int32(offset[j])
			}
			at += 4
			return true
		}
		for range q.Count {
			for j := range 4 {
				dst[at+j] = int32(offset[j]) + int32(sign)*int32(w[pos][j])
			}
			at += 4
			pos += sign
		}
		return true
	})
	return ok && at == len(dst)
}
