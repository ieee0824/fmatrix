package factorgrid

// A run updates a contiguous pair of equal-sized intervals.
// A complemented destination means reduce to one scalar, and a
// complemented source means broadcast a scalar into fresh slots.
// Forward traversal maps just the top layer onto all lower sums.
// Reverse traversal implements its transpose, including every copy.
type inclusionRun struct{ src, dst, n int }
type inclusion struct {
	runs   []inclusionRun
	offset []int // beginning of each layer, with the top at offset zero
	size   int
}

func (b binomial) inclusion() inclusion {
	f := inclusion{offset: make([]int, b.r+1)}
	for t := b.r; t >= 0; t-- {
		f.offset[t] = f.size
		f.size += b.at(b.k, t)
	}
	f.extend(b, b.k, b.r, f.offset)
	return f
}

// First solve the subproblem on exactly r points. For each new
// point j, solve the sets containing j on the earlier j points,
// then accumulate them into the sets without j. Colex ranks having
// the same maximum form one contiguous interval at every weight.
// Only the weight drops recursively, so stack depth is O(r).
func (f *inclusion) extend(b binomial, k, r int, off []int) {
	if r == 0 {
		return
	}
	if r == 1 {
		f.runs = append(f.runs, inclusionRun{off[1], ^off[0], k})
		return
	}
	for t := range r {
		f.runs = append(f.runs, inclusionRun{^off[r], off[t], b.at(r, t)})
	}
	for j := r; j < k; j++ {
		for t := 1; t <= r; t++ {
			off[t] += b.at(j, t)
		}
		f.extend(b, j, r-1, off[1:])
		for t := 1; t <= r; t++ {
			off[t] -= b.at(j, t)
		}
		for t := range r {
			f.runs = append(f.runs, inclusionRun{off[t+1] + b.at(j, t+1), off[t], b.at(j, t)})
		}
	}
}

func (f inclusion) down(x []int64) {
	for _, v := range f.runs {
		switch {
		case v.src < 0:
			a := x[^v.src]
			out := x[v.dst : v.dst+v.n]
			for i := range out {
				out[i] = a
			}
		case v.dst < 0:
			t := x[v.src : v.src+v.n]
			a := t[0]
			for _, z := range t[1:] {
				a += z
			}
			x[^v.dst] = a
		default:
			s, t := x[v.src:v.src+v.n], x[v.dst:v.dst+v.n]
			for i, z := range s {
				t[i] += z
			}
		}
	}
}

func (f inclusion) up(x []int64) {
	for i := len(f.runs) - 1; i >= 0; i-- {
		v := f.runs[i]
		switch {
		case v.src < 0:
			a := x[^v.src]
			for _, z := range x[v.dst : v.dst+v.n] {
				a += z
			}
			x[^v.src] = a
		case v.dst < 0:
			a := x[^v.dst]
			s := x[v.src : v.src+v.n]
			for j := range s {
				s[j] += a
			}
		default:
			s, t := x[v.src:v.src+v.n], x[v.dst:v.dst+v.n]
			for j, z := range t {
				s[j] += z
			}
		}
	}
}
