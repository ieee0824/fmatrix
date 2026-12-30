package rowsum

// Mul computes the full row-major integer product, modulo 2^64.
// The output, RHS and scratch arrays must be mutually disjoint.
// Scratch is measured in int64s. WorkLen(1) enables one column at a
// time; a larger slice can hold several columns of each value.
func (s *Stream) Mul(dst, b []int64, n int, work []int64) error {
	if s == nil {
		return ErrShape
	}
	p := &s.data
	if p.rows <= 0 || p.cols <= 0 || n <= 0 || len(b)/p.cols != n || len(b)%p.cols != 0 ||
		len(dst)/p.rows != n || len(dst)%p.rows != 0 {
		return ErrShape
	}
	if p.inputs == 0 {
		clear(dst)
		return nil
	}
	words := s.WorkLen(1)
	if len(work) < words {
		return ErrWork
	}
	tile := min(n, len(work)/words)
	switch {
	case p.code8 != nil:
		walk(s, p.code8, dst, b, work, n, tile)
	case p.code16 != nil:
		walk(s, p.code16, dst, b, work, n, tile)
	default:
		walk(s, p.code32, dst, b, work, n, tile)
	}
	return nil
}

func segment[T word](code []T, d int) ([]T, []T) {
	if d < 0 {
		d = int(code[0])
		code = code[1:]
	}
	return code[:d], code[d:]
}
func scalar[T word](ids []T, v []int64) int64 {
	if len(ids) == 0 {
		return 0
	}
	x := v[ids[0]]
	for _, i := range ids[1:] {
		x += v[i]
	}
	return x
}

func combine[T word](dst []int64, ids []T, v []int64, w int) {
	if len(ids) == 0 {
		clear(dst)
		return
	}
	a := int(ids[0]) * w
	if len(ids) == 1 {
		copy(dst, v[a:a+w])
		return
	}
	b := int(ids[1]) * w
	sum(dst, v[a:a+w], v[b:b+w])
	for _, x := range ids[2:] {
		j := int(x) * w
		sum(dst, dst, v[j:j+w])
	}
}

func walk[T word](s *Stream, data []T, dst, b, v []int64, n, tile int) {
	p := &s.data
	if n == 1 {
		p.bind(b, v, 1, 0, 1)
		code := data
		at := p.inputs + 1
		if s.defs == 2 {
			body := code[:2*p.body]
			for j := 0; j < len(body); j += 2 {
				v[at] = v[body[j]] + v[body[j+1]]
				at++
			}
			code = code[len(body):]
		} else {
			for range p.body {
				ids, rest := segment(code, s.defs)
				v[at] = scalar(ids, v)
				at++
				code = rest
			}
		}
		switch s.rows {
		case 1:
			for i, x := range code {
				dst[i] = v[x]
			}
		case 2:
			for i := range dst {
				dst[i] = v[code[2*i]] + v[code[2*i+1]]
			}
		default:
			for i := range dst {
				ids, rest := segment(code, s.rows)
				dst[i] = scalar(ids, v)
				code = rest
			}
		}
		return
	}
	for l := 0; l < n; {
		w := min(tile, n-l)
		p.bind(b, v, n, l, w)
		code := data
		at := (p.inputs + 1) * w
		for range p.body {
			ids, rest := segment(code, s.defs)
			combine(v[at:at+w], ids, v, w)
			at += w
			code = rest
		}
		for i := range p.rows {
			ids, rest := segment(code, s.rows)
			j := i*n + l
			combine(dst[j:j+w], ids, v, w)
			code = rest
		}
		l += w
	}
}
