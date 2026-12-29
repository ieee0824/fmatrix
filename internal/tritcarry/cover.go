package tritcarry

import "math"

// A span writes [first,first+rows). The first span is always a prefix
// and the second, when present, a suffix. At most two rows are repeated.
type coverSpan struct {
	first, rows int
	nine        bool
}

func (s coverSpan) units() int {
	if s.nine {
		return 2 * (s.rows / 18)
	}
	return s.rows / 10
}

// coverLayout maximizes the number of 18-row groups subject to the exact
// byte allowance of PackNine. One unit is 2*k bytes. In a full cover,
// x eighteen-row groups and y ten-row groups use 2x+y units and cover
// 10(2x+y)-2x rows. No feasible solution under this budget can use
// more x than min(u/2,(10u-m)/2). The bound is attained for m>=62.
func coverLayout(m int) (spans [2]coverSpan, ok bool) {
	if m < 18 {
		return spans, false
	}
	u := 2*(m/18) + (m%18)/8
	if 10*u < m {
		return spans, false
	}
	x := min(u/2, (10*u-m)/2)
	y := u - 2*x
	switch {
	case x > 0 && y > 0:
		spans[0] = coverSpan{0, 18 * x, true}
		spans[1] = coverSpan{m - 10*y, 10 * y, false}
	case y == 0:
		spans[0] = coverSpan{0, 18 * x, true}
		if 18*x > m {
			spans[0].rows -= 18
			spans[1] = coverSpan{m - 18, 18, true}
		}
	default:
		spans[0] = coverSpan{0, 10 * y, false}
		if 10*y > m {
			spans[0].rows -= 10
			spans[1] = coverSpan{m - 10, 10, false}
		}
	}
	return spans, true
}

// CoverPlan represents a ternary left using at most the body bytes of
// NinePlan. It needs no right scratch for one or two columns. Callers
// may share a plan with disjoint outputs and workspaces.
type CoverPlan struct {
	m, k     int
	spans    [2]coverSpan
	data     []int8
	fallback *NinePlan
}

// PackCover uses only whole 18-row and 10-row groups whenever a complete
// cover exists for m>=18. It retains the NinePlan path for smaller or
// infeasible heights. Input is row major and is not retained.
func PackCover(a []int8, m, k int) (*CoverPlan, error) {
	if m < 1 || k < 128 || k > MaxInner || k%128 != 0 || m > math.MaxInt/k || len(a) != m*k {
		return nil, ErrShape
	}
	spans, ok := coverLayout(m)
	p := &CoverPlan{m: m, k: k, spans: spans}
	if !ok {
		q, e := PackNine(a, m, k)
		if e != nil {
			return nil, e
		}
		p.fallback = q
		return p, nil
	}
	p.data = make([]int8, 2*(spans[0].units()+spans[1].units())*k)
	at := 0
	for _, s := range spans {
		if s.rows == 0 {
			break
		}
		end := at + 2*s.units()*k
		hi := (s.first + s.rows) * k
		src := a[s.first*k : hi : hi]
		z := p.data[at:end:end]
		var valid bool
		if s.nine {
			valid = packNine(z, src, s.rows, k)
		} else {
			valid = Six.encode(z, src, s.rows, k)
		}
		if !valid {
			return nil, ErrTrit
		}
		at = end
	}
	return p, nil
}

func (p *CoverPlan) Bytes() int {
	if p.fallback != nil {
		return p.fallback.Bytes()
	}
	return len(p.data)
}
func (p *CoverPlan) BackingBytes() int {
	if p.fallback != nil {
		return p.fallback.BackingBytes()
	}
	return cap(p.data)
}
func (p *CoverPlan) WorkLen(n int) int {
	if p == nil || p.m < 18 || n != 4 {
		return 0
	}
	return n * p.k
}

// Mul writes the m-by-n product in row order. Repeated rows are
// overwritten, never accumulated twice. B, dst and w must be disjoint.
func (p *CoverPlan) Mul(dst []int32, b []int8, n int, w []int8) error {
	if p == nil || p.m < 1 || p.k < 128 || (n != 1 && n != 2 && n != 4) || len(b) != p.k*n || len(dst) != p.m*n || len(w) < p.WorkLen(n) {
		return ErrShape
	}
	if p.fallback != nil {
		rows := 36
		if n == 4 {
			rows = 18
		}
		return p.fallback.Mul(dst, b, n, rows, w)
	}
	// Both 4-column readers accept the same permutation. Transpose once.
	right := b[:len(b):len(b)]
	if n == 4 {
		right = w[: 4*p.k : 4*p.k]
		if !wideRight(right, b, p.k, 4) {
			rightGo(right, b, p.k, 4)
		}
	}
	at := 0
	for _, s := range p.spans {
		if s.rows == 0 {
			break
		}
		end := at + 2*s.units()*p.k
		hi := (s.first + s.rows) * n
		out := dst[s.first*n : hi : hi]
		z := p.data[at:end:end]
		if s.nine {
			var ok bool
			if n == 4 {
				ok = wideNine(out, z, right, s.rows, p.k)
			} else {
				ok = streamNine(out, z, right, s.rows, p.k, n, 36)
			}
			if !ok {
				mulNineGo(out, z, right, s.rows, p.k, n)
			}
		} else if n == 4 {
			Six.multiply(out, z, right, s.rows, p.k, n)
		} else {
			Six.streamBlocks(out, z, right, s.rows, p.k, n, 30)
		}
		at = end
	}
	return nil
}
