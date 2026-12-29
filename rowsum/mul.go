package rowsum

import "math"

// WorkLen returns the number of int64s for a tile of n right columns,
// or -1 for invalid parameters. WorkLen(1) is always sufficient.
func (p *Matrix) WorkLen(n int) int {
	if p == nil || p.rows <= 0 || n < 1 {
		return -1
	}
	if p.inputs == 0 {
		return 0
	}
	words := 1 + p.inputs + p.body
	if n > math.MaxInt/words {
		return -1
	}
	return n * words
}

// Mul writes the full row-major product of p and a k by n right
// matrix. Output, right and work arrays must be disjoint. Values are
// residues mod 2^64, exact for signed results that fit. All tables are
// rebuilt from b. No allocation is needed on successful calls.
func (p *Matrix) Mul(dst, b []int64, n int, work []int64) error {
	if p == nil || p.rows <= 0 || p.cols <= 0 || n <= 0 || len(b)/p.cols != n || len(b)%p.cols != 0 ||
		len(dst)/p.rows != n || len(dst)%p.rows != 0 {
		return ErrShape
	}
	if p.inputs == 0 {
		clear(dst)
		return nil
	}
	words := p.WorkLen(1)
	if len(work) < words {
		return ErrWork
	}
	tile := min(n, len(work)/words)
	switch {
	case p.code8 != nil:
		run(p, p.code8, dst, b, work, n, tile)
	case p.code16 != nil:
		run(p, p.code16, dst, b, work, n, tile)
	default:
		run(p, p.code32, dst, b, work, n, tile)
	}
	return nil
}

func (p *Matrix) bind(b, t []int64, n, l, w int) {
	clear(t[:w])
	if p.values == nil && p.columns == nil && w == n {
		copy(t[w:], b)
		return
	}
	for i := range p.inputs {
		j := i
		if p.columns != nil {
			j = int(p.columns[i])
		}
		src := b[j*n+l : j*n+l+w]
		target := t[(i+1)*w : (i+2)*w]
		if p.values == nil || p.values[i] == 1 {
			copy(target, src)
		} else {
			a := p.values[i]
			for h, x := range src {
				target[h] = a * x
			}
		}
	}
}

func run[T word](p *Matrix, code []T, dst, b, work []int64, n, tile int) {
	body, output := code[:2*p.body], code[2*p.body:]
	if n == 1 {
		p.bind(b, work, 1, 0, 1)
		at := p.inputs + 1
		for i := 0; i < len(body); i += 2 {
			work[at] = work[body[i]] + work[body[i+1]]
			at++
		}
		if p.inline {
			for i := range dst {
				a, z := output[2*i], output[2*i+1]
				v := work[a]
				if z != 0 {
					v += work[z]
				}
				dst[i] = v
			}
		} else {
			for i, x := range output {
				dst[i] = work[x]
			}
		}
		return
	}
	for l := 0; l < n; {
		w := min(n-l, tile)
		p.bind(b, work, n, l, w)
		at := (p.inputs + 1) * w
		for j := 0; j < len(body); j += 2 {
			x, y := int(body[j])*w, int(body[j+1])*w
			sum(work[at:at+w], work[x:x+w], work[y:y+w])
			at += w
		}
		if p.inline {
			for i := range p.rows {
				x, y := int(output[2*i])*w, int(output[2*i+1])*w
				d := dst[i*n+l : i*n+l+w]
				if y == 0 {
					copy(d, work[x:x+w])
				} else {
					sum(d, work[x:x+w], work[y:y+w])
				}
			}
		} else {
			for i, t := range output {
				x := int(t) * w
				copy(dst[i*n+l:i*n+l+w], work[x:x+w])
			}
		}
		l += w
	}
}

func sum(dst, x, y []int64) {
	for i, v := range x {
		dst[i] = v + y[i]
	}
}
