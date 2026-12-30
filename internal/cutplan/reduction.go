package cutplan

// Local input/output maps. The new block is F D V. The other
// coordinates leave the computation via a partial permutation M.
// P and R are square, but may be singular.
type reduction struct {
	P, R, F, V, M   matrix
	inRank, outRank int
}

// D is internal, X enters the cluster, E exits. There may be no
// inputs, no outputs or no exterior. Transposing a wide block is
// essential for bounding both live dimensions by a+b.
func shrink(d, x, e matrix) reduction {
	h, w := d.rows, d.cols
	if x.rows != h || e.cols != w {
		panic("nonconforming cluster")
	}
	if h < w {
		z := shrink(d.tr(), e.tr(), x.tr())
		return reduction{z.R.tr(), z.P.tr(), z.V.tr(), z.F.tr(), z.M.tr(), z.outRank, z.inRank}
	}
	// Column elimination separates W and K with E K=0.
	qr, ir, b := compressRows(e.tr())
	q, inv := qr.tr(), ir.tr()
	left := q.left(b)
	k := q.sub(0, w, b, w)

	_, _, a := compressRows(x)
	u, ui, _ := compressRows(join(x, d.mul(left)))
	s := min(h, a+b)
	// Retire t inputs and pair them with t output positions.
	// There is no rank requirement on the resulting paired columns.
	m := u.mul(d).mul(k)
	t := min(h-s, w-b)
	c := w - b - t
	// Place the null columns first, with the same reversal in
	// the corresponding rows of the inverse.
	l, li, _ := compressRows(m.sub(s, h, 0, w-b).tr())
	change := zeros(w-b, w-b)
	for i := range w - b {
		change.at(i, w-b-i-1).SetInt64(1)
	}
	q = join(left, k.mul(l.tr()).mul(change))
	r := direct(eye(b), change.mul(li.tr())).mul(inv)
	v := q.left(b + c)
	k2 := q.sub(0, w, b+c, w)
	p := zeros(h, h)
	p.copyIn(0, 0, ui.left(s))
	p.copyIn(0, s, d.mul(k2))
	perm := zeros(h-s, t)
	perm.copyIn(0, 0, eye(t))
	return reduction{p, r, u.top(s), v, perm, a, b}
}
func (z reduction) core(d matrix) matrix { return z.F.mul(d).mul(z.V) }
func (z reduction) liveOut() int         { return z.F.rows }
func (z reduction) liveIn() int          { return z.V.cols }
func (z reduction) expand(next matrix) matrix {
	return z.P.mul(direct(next, z.M)).mul(z.R)
}
