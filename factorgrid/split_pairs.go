package factorgrid

// Signed pair sums, exactly over integers. The symmetric mixing matrix
// has diagonal d=(-2)^t and off-diagonal 2. Below the top, both
// coefficients are even. Half constants are formed before any product
// and no intermediate result is ever divided, shifted or widened.
func (p *Johnson) splitPairs(work []int64) {
	f := p.f
	x, y := work[:f.size], work[f.size:]
	if p.r == 2 {
		splitSix(x, y)
		return
	}
	var buf [17]int
	ends := buf[:p.r+1]
	f.boundaries(ends)
	n := p.n / 2
	if p.method == RedirectPairs {
		f.directDown(x, y, n, ends)
	} else {
		f.splitDown(x, y, ends, n)
	}
	f.lowDown(y, ends)
	q := p.r - 1
	end := f.size
	for j, start := range f.offset[:q] {
		t := q - j
		switch t {
		case 1:
			for i := start; i < end; i++ {
				x[i] *= -2
			}
		case 2:
			for i := start; i < end; i++ {
				y[i] *= 3
			}
		default:
			half := int64(1) << (t - 1)
			if t&1 != 0 {
				half = -half
			}
			a, b := half-1, half+1
			for i := start; i < end; i++ {
				x[i] *= a
				y[i] *= b
			}
		}
		end = start
	}
	f.up(x)
	if p.method == RedirectPairs {
		f.directFinish(x, y, n, ends)
		return
	}
	for i := len(ends) - 1; i > 0; i-- {
		f.splitReverse(x, y, ends[i-1], ends[i], n)
	}
	f.splitReverse(x, y, 0, ends[0], n)
}

// S=Y-X, R=X+Y. Put X back in the top layer as soon as each
// S block is consumed. The lower slots of R are still uninitialized.
func (f inclusion) splitDown(x, y []int64, ends []int, n int) {
	lo := 0
	for _, hi := range ends {
		start, count := f.block(lo, hi)
		u, v := x[start:start+count], y[start:start+count]
		old := y[n : n+count]
		for i, z := range u {
			old[i] = z
			u[i], v[i] = v[i]-z, v[i]+z
		}
		inclusion{runs: f.runs[lo:hi]}.down(x)
		copy(u, old)
		lo = hi
	}
}

// At the top the two outputs must include X+2Y and 2X+Y.
// V-U+R and V+U give both with U_top=X and V_top=R.
// Preserve one block of R in the now dead lower slots of U.
func (f inclusion) splitReverse(x, y []int64, lo, hi, n int) {
	start, count := f.block(lo, hi)
	u, v := x[start:start+count], y[start:start+count]
	old := x[n : n+count]
	copy(old, v)
	f.lowReverse(y, lo, hi)
	for i, z := range u {
		u[i], v[i] = v[i]-z+old[i], v[i]+z
	}
}

// q=1 has just one lower scalar and no child runs to prune.
func splitSix(x, y []int64) {
	s := y[0] - x[0]
	for i := 1; i < 3; i++ {
		s += y[i] - x[i]
	}
	u := -2 * s
	for i, z := range x[:3] {
		a, b := z+u, z+y[i]
		x[i], y[i] = b-a+b, b+a
	}
}
