package pascaltable

// Extension produces Count consecutive table words by adding a single
// four-component difference b[Add]-b[Remove] to a previously built range.
// Both source and destination are word indices, not byte offsets.
type Extension struct {
	Src, Dst, Count uint64
	Add, Remove     int
}

// Seeds is the number of right operand rows copied, in input order, to
// the final words of the table before processing any extensions.
// For an all-singleton plan no table data is needed.
func (p *Plan) Seeds() int {
	if p == nil || p.point.End[1] == 0 {
		return 0
	}
	return int(p.point.End[1]) + 1
}

// Extensions visits an in-place construction for any valid staircase.
// At level i the final group, with largest column y=i+End[i]-1,
// is the prefix of level i-1 that starts at parent. Do not write it.
// Instead place all smaller groups before it. Each next column x
// extends the same old prefix, changing only the common offset.
func (p *Plan) Extensions(yield func(Extension) bool) bool {
	if p == nil || yield == nil {
		return false
	}
	parent := p.point.Words - uint64(p.Seeds())
	for i := 2; i < len(p.point.End) && p.point.End[i] != 0; i++ {
		y := i + int(p.point.End[i]) - 1
		first := parent - choose(y, i)
		dst := first
		for x := i - 1; x < y; x++ {
			size := choose(x, i-1)
			if !yield(Extension{Src: parent, Dst: dst, Count: size, Add: x, Remove: y}) {
				return false
			}
			dst += size
		}
		parent = first
	}
	return true
}

// Build4 fills the shared table without a second vector buffer.
// An i-subset is represented by its sum minus one pivot for each
// level 2 through i. A repeated pivot denotes repeated subtraction.
// Even without cancellations 2*i-1 <= 61 signed bytes fit in int16.
func (p *Plan) Build4(w [][4]int16, b []int8) bool {
	if p == nil || len(b) != 4*p.n || uint64(len(w)) < p.point.Words {
		return false
	}
	n := p.Seeds()
	if n == 0 {
		w[0] = [4]int16{}
		return true
	}
	start := int(p.point.Words) - n
	for i := range n {
		for j := range 4 {
			w[start+i][j] = int16(b[4*i+j])
		}
	}
	return p.Extensions(func(op Extension) bool {
		var d [4]int16
		for lane := range 4 {
			d[lane] = int16(b[4*op.Add+lane]) - int16(b[4*op.Remove+lane])
		}
		for j := range int(op.Count) {
			x := w[int(op.Src)+j]
			for lane := range 4 {
				x[lane] += d[lane]
			}
			w[int(op.Dst)+j] = x
		}
		return true
	})
}
