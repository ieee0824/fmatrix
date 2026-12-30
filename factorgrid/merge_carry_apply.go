package factorgrid

// Mul computes y=A*x modulo 2^64. Input and output may coincide
// exactly. WorkLen words suffice; WorkLenFor allows four RHS at once.
func (p *MergeCarry) Mul(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, false)
}

// MulTranspose computes y=A^T*x with the same storage contract.
func (p *MergeCarry) MulTranspose(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, true)
}

func (p *MergeCarry) apply(y, x []int64, width int, w []int64, tr bool) error {
	if p == nil || p.tape == nil || width < 1 || len(x) == 0 || len(y) == 0 {
		return ErrShape
	}
	if p.layout.Fallback {
		return p.tape.apply(y, x, width, w, tr)
	}
	m, n := p.tape.outputs, p.tape.inputs
	back := tr != p.tape.reverse
	if back {
		m, n = n, m
	}
	if len(x)%width != 0 || len(x)/width != n || len(y)%width != 0 || len(y)/width != m ||
		(len(y) != len(x) && &x[0] == &y[0]) {
		return ErrShape
	}
	if len(w) < p.WorkLen() {
		return ErrWork
	}
	if p.layout.IndexBits == 16 {
		carryCode[uint16](p.tape.short.refs).run(p, y, x, width, w, back)
	} else {
		carryCode[uint32](p.tape.long.refs).run(p, y, x, width, w, back)
	}
	return nil
}

type carryCode[T tapeIndex] []T

func (c carryCode[T]) run(p *MergeCarry, y, x []int64, n int, w []int64, back bool) {
	j := 0
	if len(w) >= 4*p.WorkLen() {
		for ; j <= n-4; j += 4 {
			if back {
				c.backward4(p, y[j:], x[j:], n, w)
			} else {
				c.forward4(p, y[j:], x[j:], n, w)
			}
		}
	}
	for ; j < n; j++ {
		if back {
			c.backward(p, y[j:], x[j:], n, w)
		} else {
			c.forward(p, y[j:], x[j:], n, w)
		}
	}
}
