package panel

import "math"

// Sizes gives minimum slice lengths in elements. These are independent
// of n except that a single four-column panel uses b and dst directly.
type Sizes struct{ Right, Table, Output int }

// Bytes returns the workspace size in bytes.
func (s Sizes) Bytes() int64 { return int64(s.Right) + 4*int64(s.Table) + 4*int64(s.Output) }

// Workspace belongs to the caller and can be reused across products.
// Its buffers must not overlap the inputs or the destination.
type Workspace struct {
	Right  []int8
	Table  []uint32
	Output []int32
}

// Make allocates a workspace with the requested element counts.
func (s Sizes) Make() Workspace {
	return Workspace{make([]int8, s.Right), make([]uint32, s.Table), make([]int32, s.Output)}
}

// Sizes reports temporary storage needed for one m by k times k by n
// product. No temporary is proportional to m*n or k*n.
func (p *Plan) Sizes(n int) (Sizes, error) {
	if p == nil || p.m == 0 || n < 1 || p.m > (math.MaxInt/4)/n || p.k > math.MaxInt/n {
		return Sizes{}, ErrShape
	}
	s := Sizes{Table: p.TableLen()}
	if n != 4 {
		s.Right = 4 * p.k
		s.Output = 4 * p.m
	}
	return s, nil
}

// Mul replaces dst by A*b, in row-major order. b has k*n elements and
// dst has m*n. All workspace validation precedes the first write. Use
// Sizes(n) to allocate once. The final partial panel is zero-padded and
// only its requested columns are stored. Mul does not allocate.
func (p *Plan) Mul(dst []int32, b []int8, n int, w Workspace) error {
	if n == 4 {
		return p.Mul4(dst, b, w.Table)
	}
	s, err := p.Sizes(n)
	if err != nil || len(dst) != p.m*n || len(b) != p.k*n || len(w.Right) < s.Right || len(w.Table) < s.Table || len(w.Output) < s.Output {
		return ErrShape
	}
	right, output := w.Right[:s.Right], w.Output[:s.Output]
	for col := 0; col < n; {
		width := min(4, n-col)
		gather(right, b[col:], n, width)
		if err := p.Mul4(output, right, w.Table); err != nil {
			return err
		}
		scatter(dst[col:], output, n, width)
		col += width
	}
	return nil
}

func portableGather(out, src []int8, stride, width int) {
	if width < 4 {
		clear(out)
	}
	for j := 0; j < len(out); j += 4 {
		base := (j / 4) * stride
		copy(out[j:j+width], src[base:base+width])
	}
}

func portableScatter(dst, src []int32, stride, width int) {
	for j := 0; j < len(src); j += 4 {
		base := (j / 4) * stride
		copy(dst[base:base+width], src[j:j+width])
	}
}
