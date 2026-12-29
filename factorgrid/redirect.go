package factorgrid

// During a root group, read the top directly from S=Y-X held in the
// unused next layer of Y. X remains in place for the top correction.
func (f inclusion) directDown(x, y []int64, n int, ends []int) {
	lo := 0
	for _, hi := range ends {
		start, count := f.block(lo, hi)
		diff := y[n : n+count]
		a, b := x[start:start+count], y[start:start+count]
		for i, s := range a {
			diff[i], b[i] = b[i]-s, s+b[i]
		}
		for _, run := range f.runs[lo:hi] {
			i := run.src
			if i < 0 {
				i = ^i
			}
			in := x[i:]
			if i < n {
				in = diff[i-start:]
			}
			switch {
			case run.src < 0:
				v := in[0]
				out := x[run.dst : run.dst+run.n]
				for j := range out {
					out[j] = v
				}
			case run.dst < 0:
				v := in[0]
				for _, z := range in[1:run.n] {
					v += z
				}
				x[^run.dst] = v
			default:
				out := x[run.dst : run.dst+run.n]
				for j, z := range in[:run.n] {
					out[j] += z
				}
			}
		}
		lo = hi
	}
}

// In a reverse root group, the child normally starts with a copy
// from [b,b+m) to [a,a+m). Its first reads can use the original
// source until a slot is updated. The first addition to a top slot
// reads R and writes to scratch. Further additions stay in scratch.
func (f inclusion) directReverse(y, temp []int64, n, start, lo, hi int) {
	last := hi - 2
	a, b, m := -1, -1, 0
	if lo != 0 {
		r := f.runs[last]
		a, b, m = r.src, r.dst, r.n
		last--
	}
	for at := last; at >= lo; at-- {
		z := f.runs[at]
		i, j := z.src, z.dst
		if i < 0 {
			i = ^i
		}
		if j < 0 {
			j = ^j
		}
		left, right := y[i:], y[j:]
		out := left
		if i < n {
			out = temp[i-start:]
			if j != a && !(lo == 0 && at == last) {
				left = out
			}
		}
		if j == a {
			right = y[b:]
		}
		if i >= a && i < a+m && j == b+m && z.src >= 0 && z.dst >= 0 {
			left = y[b+i-a:]
		}
		switch {
		case z.src < 0:
			u := left[0]
			for _, v := range right[:z.n] {
				u += v
			}
			out[0] = u
		case z.dst < 0:
			e := right[0]
			for t, u := range left[:z.n] {
				out[t] = u + e
			}
		default:
			for t, u := range left[:z.n] {
				out[t] = u + right[t]
			}
		}
	}
}

func (f inclusion) directFinish(x, y []int64, n int, ends []int) {
	for i := len(ends) - 1; i >= 0; i-- {
		lo, hi := 0, ends[i]
		if i > 0 {
			lo = ends[i-1]
		}
		start, count := f.block(lo, hi)
		tmp := x[n : n+count]
		f.directReverse(y, tmp, n, start, lo, hi)
		u, v := x[start:start+count], y[start:start+count]
		for j, r := range tmp {
			u[j], v[j] = r-u[j]+v[j], r+u[j]
		}
	}
}
