//go:build !armprobe || mirrorprobe

package indexpanel

// MirrorMode operates on all a-subsets in increasing mask order, with
// 3 <= a <= n/2, n <= 22. Every result has four signed 32-bit lanes.
type MirrorMode byte

const (
	// A tape with no reverse tails, just the largest one, or all of them.
	MirrorPath MirrorMode = iota + 1
	MirrorLast
	MirrorAll
	// Prepare the adjacent differences only once per multiplication.
	MirrorPathTable
	MirrorLastTable
	MirrorAllTable
	// A different objective: minimum dependency depth at a(n-a) positive
	// intervals, n differences and at most one, two or three exchanges.
	MirrorLevel1
	MirrorLevel2
	MirrorLevel3
)

const (
	mirrorReverse = 1 << 5
	mirrorSpecial = 1 << 6
)

type MirrorPlan struct {
	n, a, m int
	tape    []uint32
	work    int
	// Used only for the depth objective. When width>0 the last work
	// entry is a difference of two width-term sums, not a column pair.
	level        *ColexPlan
	first, width int
}

// PackMirror checks every bit and the exact original row order.
func PackMirror(left []int8, m, n int, mode MirrorMode) (*MirrorPlan, error) {
	return NewMirror(n, colexWeight(left, m, n), mode)
}

// NewMirror constructs a plan without materializing the left matrix.
func NewMirror(n, a int, mode MirrorMode) (*MirrorPlan, error) {
	if n < 6 || n > colexLimit || a < 3 || a > n/2 || mode < MirrorPath || mode > MirrorLevel3 {
		return nil, ErrShape
	}
	p := &MirrorPlan{n: n, a: a, m: colexBinomial(n, a)}
	if mode >= MirrorLevel1 {
		p.levels(int(mode-MirrorLevel1) + 1)
	} else {
		p.intervals([3]int{0, 1, a - 1}[(mode-MirrorPath)%3], mode >= MirrorPathTable)
	}
	return p, nil
}

func (p *MirrorPlan) Rows() int { return p.m }

// Bytes counts the image used by the multiplication, including n, a
// and the mode. The two extra fields for a wide jump fit in two bytes.
func (p *MirrorPlan) Bytes() int {
	if p.level != nil {
		if p.width != 0 {
			return p.level.Bytes() + 2
		}
		return p.level.Bytes()
	}
	return 3 + 4*len(p.tape)
}

func (p *MirrorPlan) WorkLen4() int { return p.work }

// For a layer with largest selected column x=a+i, b is the largest
// missing column. The previous C(b,i) rows are the parents for a
// positive interval. A reverse tail combines b=2i,...,i into one
// interval of length C(2i+1,i), again with the nearest possible parents.
// A reverse word has a second word for the first child's positive
// displacement, except when that child comes directly from the seed.
func (p *MirrorPlan) intervals(tails int, table bool) {
	n, a := p.n, p.a
	special := n == 2*a && tails > 0
	size := a*(n-a) - tails*(2*a-1-tails)/2 + tails
	if special {
		size--
	}
	p.tape = make([]uint32, 0, size)
	if table {
		p.work = 4 * (n - 1)
		if special {
			p.work -= 4
		}
	}
	for i := 0; i < n-a; i++ {
		for b := a + i - 1; b >= i; b-- {
			if i >= a-tails && i < a && b == 2*i {
				code := uint32(colexBinomial(b+1, i))<<7 | mirrorReverse | uint32(b)
				if special && i == a-1 {
					p.tape = append(p.tape, code|mirrorSpecial)
				} else {
					p.tape = append(p.tape, code, uint32(colexBinomial(b, i)))
				}
				break
			}
			p.tape = append(p.tape, uint32(colexBinomial(b, i))<<7|uint32(b))
		}
	}
}

// Choose the short jump on a tie. Otherwise replace a single trailing
// singleton in layer t. Its parent is the rank of the mask with columns
// [0,h) and [t+1,t+a-h] selected. The existing tape format suffices.
func (p *MirrorPlan) levels(h int) {
	a, q := p.a, p.n-p.a
	r := min(a, (2*q+1)/3)
	short := q*r - r*(r-1)/2 + 1 - r*r/4
	if r == a {
		short--
	}
	saving := min(q-a+1, (h*q-(h-1)*(h-2)/2)/(h+1))
	if short <= a*q-a*(a-1)/2-saving {
		p.level, _ = NewColex(p.n, a, ColexJumpTable)
		p.work = p.level.WorkLen4()
		return
	}
	p.level, _ = NewColex(p.n, a, ColexBroomTable)
	p.work = p.level.WorkLen4() + 4
	t := q - saving
	p.first, p.width = t+a-h+1, h
	rank := 0
	for j := 0; j < a-h; j++ {
		rank += colexBinomial(t+1+j, h+j+1)
	}
	p.level.ops[(t+1)*a-1] = colexOp{uint32(rank), 1<<10 | uint32(len(p.level.diffs))}
}

// Start from the first term rather than a zero vector. For the two
// objectives a shared partial sum saves either an extra adjacent
// difference at n=2a, or h-1 additions on the new jump.
func mirrorSum(b []int8, n int) (v [4]int32) {
	for j, x := range (*[4]int8)(b) {
		v[j] = int32(x)
	}
	for i := 1; i < n; i++ {
		for j, x := range (*[4]int8)(b[4*i:]) {
			v[j] += int32(x)
		}
	}
	return
}

func (p *MirrorPlan) Mul4(dst []int32, b []int8, w []uint32) error   { return p.mul(dst, b, w, true) }
func (p *MirrorPlan) MulGo4(dst []int32, b []int8, w []uint32) error { return p.mul(dst, b, w, false) }

func (p *MirrorPlan) mul(dst []int32, b []int8, w []uint32, native bool) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.n || len(w) < p.work {
		return ErrShape
	}
	if p.level != nil {
		var seed [4]int32
		if p.width == 0 {
			seed = mirrorSum(b, p.a)
		} else {
			seed = mirrorSum(b, p.width)
			hi := mirrorSum(b[4*p.first:], p.width)
			for j := range 4 {
				w[p.work-4+j] = uint32(hi[j] - seed[j])
			}
			for i := p.width; i < p.a; i++ {
				for j, x := range (*[4]int8)(b[4*i:]) {
					seed[j] += int32(x)
				}
			}
		}
		*(*[4]int32)(dst) = seed
		if !native || !p.level.nativeRuns(dst, b, w) {
			p.level.runsGo(dst, b, w)
		}
		return nil
	}

	var extra [4]int32
	if p.n == 2*p.a && p.tape[len(p.tape)-1]&mirrorSpecial != 0 {
		partial := mirrorSum(b, p.a-1)
		for j := range 4 {
			dst[j] = partial[j] + int32(b[4*(p.a-1)+j])
			extra[j] = partial[j] + int32(b[4*(p.n-1)+j])
		}
	} else {
		*(*[4]int32)(dst) = mirrorSum(b, p.a)
	}
	w = w[:p.work]
	if !native || !p.nativeMirror(dst, b, w, &extra) {
		p.mirrorGo(dst, b, w, &extra)
	}
	return nil
}

func (p *MirrorPlan) mirrorGo(dst []int32, b []int8, w []uint32, extra *[4]int32) {
	for i := 0; i < len(w); i += 4 {
		for j := range 4 {
			w[i+j] = uint32(int32(b[i+j+4]) - int32(b[i+j]))
		}
	}
	at := 4
	for k := 0; k < len(p.tape); k++ {
		code := p.tape[k]
		length := int(code >> 7)
		var d [4]int32
		if code&mirrorSpecial == 0 {
			col := code & 31
			if len(w) == 0 {
				d = colexDiff(b, (col+1)<<5|col)
			} else {
				for j, x := range (*[4]uint32)(w[4*col:]) {
					d[j] = int32(x)
				}
			}
		}
		if code&mirrorReverse == 0 {
			from := at - 4*length
			for range length {
				for j := range 4 {
					dst[at+j] = dst[from+j] + d[j]
				}
				at += 4
				from += 4
			}
			continue
		}
		first := *extra
		if code&mirrorSpecial == 0 {
			k++
			from := at - 4*int(p.tape[k])
			for j := range 4 {
				first[j] = dst[from+j] + d[j]
			}
		}
		*(*[4]int32)(dst[at:]) = first
		for j := range 4 {
			d[j] = first[j] + dst[at-4+j]
		}
		from := at - 8
		at += 4
		for i := 1; i < length; i++ {
			for j := range 4 {
				dst[at+j] = d[j] - dst[from+j]
			}
			at += 4
			from -= 4
		}
	}
}
