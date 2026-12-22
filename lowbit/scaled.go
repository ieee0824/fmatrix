package lowbit

import (
	"errors"
	"math"
)

var ErrScale = errors.New("lowbit: expected finite nonnegative scales")

// ScaledLeft keeps one FP32 scale per row and group of columns.
// Group sums remain exact signed integers until the final scale.
// There is no implicit quantization of the matrix or the vector.
type ScaledLeft struct {
	layout        Left
	entropy       *EntropyLeft
	index         *IndexedLeft
	group, groups int
	scales        []float32
	balanced      bool
	quad          bool
}

// WithScales attaches row-major multipliers. The last group of each
// row can be shorter. There must be m*ceil(k/group) multipliers.
func (l *Left) WithScales(group int, scale []float32) (*ScaledLeft, error) {
	data := *l
	data.sum = nil // Row sums are needed only for a packed right operand.
	return (&ScaledLeft{layout: data}).configure(group, scale)
}

// WithScales retains the entropy-coded stream without expanding it.
func (e *EntropyLeft) WithScales(group int, scale []float32) (*ScaledLeft, error) {
	l := Left{m: e.m, k: e.k, width: e.width, pitch: e.pitch}
	data := *e
	data.sum = nil
	return (&ScaledLeft{layout: l, entropy: &data}).configure(group, scale)
}

// WithScales accepts multipliers in the original row order, even when
// the packed data use a different pairing.
func (p *IndexedLeft) WithScales(group int, scale []float32) (*ScaledLeft, error) {
	data := *p
	data.layout.sum = nil
	return (&ScaledLeft{layout: data.layout, index: &data}).configure(group, scale)
}

func (s *ScaledLeft) configure(group int, scale []float32) (*ScaledLeft, error) {
	m, k, w := s.layout.Dims()
	if m == 0 || group < 1 || group > k {
		return nil, ErrShape
	}
	if group > math.MaxInt32>>uint(w+6) {
		return nil, ErrRange
	}
	s.group = group
	s.groups = 1 + (k-1)/group
	if len(scale) != m*s.groups {
		return nil, ErrShape
	}
	s.scales = make([]float32, len(scale))
	for i := 0; i < m; i += 8 {
		rows := min(m-i, 8)
		for r := range rows {
			source := r
			if rows == 8 && s.index != nil && s.index.order != nil {
				source = int(s.index.order[r])
			}
			for g, v := range scale[(i+source)*s.groups : (i+source+1)*s.groups] {
				if !(v >= 0 && v <= math.MaxFloat32) {
					return nil, ErrScale
				}
				s.scales[i*s.groups+g*rows+r] = v
			}
		}
	}
	return s, nil
}

// Bytes includes all retained scales as well as the compressed matrix.
func (s *ScaledLeft) Bytes() int64 {
	cost := 4 * int64(len(s.scales))
	if s.entropy != nil {
		return cost + s.entropy.Bytes()
	}
	if s.index != nil {
		return cost + s.index.Bytes()
	}
	return cost + s.layout.Bytes()
}

// Workspace returns minimum lengths of the two temporary slices,
// measured in int8 and int32 elements respectively.
func (s *ScaledLeft) Workspace() (packed, sums int) {
	if s.entropy != nil {
		packed = s.entropy.WorkBytes()
	}
	if s.index != nil {
		packed = s.index.WorkBytes()
	}
	if s.layout.width != 8 && !s.balanced {
		sums = s.groups
	}
	return
}

// MulVec computes each group dot, converts it to FP32, multiplies by
// the corresponding scale and adds in increasing group order. Products
// and sums round separately. FP32 range remains the caller's concern.
// Work must not overlap x. An error leaves dst unchanged.
func (s *ScaledLeft) MulVec(dst []float32, x []int8, work []int8, sums []int32) error {
	l := s.layout
	if l.m == 0 || len(dst) != l.m || len(x) != l.k {
		return ErrShape
	}
	unit, count := s.Workspace()
	if len(work) < unit || len(sums) < count {
		return ErrWorkspace
	}
	for g := range count {
		start := g * s.group
		sums[g] = vectorSum(x[start : start+min(l.k-start, s.group)])
	}
	stride := l.pitch * l.width
	strips := (l.m + 7) / 8
	var a ansCursor
	var d indexCursor
	if unit != 0 {
		strips = min(strips, len(work)/unit*unit/stride)
		if s.entropy != nil {
			a = s.entropy.cursor()
		} else {
			d = s.index.cursor()
		}
	}
	for i := 0; i < l.m; {
		rows := min(l.m-i, strips*8)
		size := (rows + 7) / 8 * stride
		var data []int8
		if unit == 0 {
			start := i / 8 * stride
			data = l.data[start : start+size]
		} else {
			data = work[:size]
			if s.entropy != nil {
				a.decode(data, s.entropy.table)
			} else {
				d.decode(data)
			}
		}
		s.panel(dst[i:i+rows], data, x, sums, s.scales[i*s.groups:(i+rows)*s.groups])
		i += rows
	}
	if s.index != nil {
		restoreOrder(dst, s.index.order, 1)
	}
	return nil
}

func (s *ScaledLeft) panel(dst []float32, data, x []int8, sums []int32, scales []float32) {
	first := s.nativeScaled(dst, data, x, sums, scales)
	if first < len(dst) {
		s.separate(dst, data, x, sums, scales, first)
	}
}

func (s *ScaledLeft) separate(dst []float32, data, x []int8, sums []int32, scales []float32, first int) {
	w := s.layout.width
	stride := s.layout.pitch * w
	for i := first; i < len(dst); i += 8 {
		rows := min(8, len(dst)-i)
		strip := data[i/8*stride : (i/8+1)*stride]
		var y [8]float32
		for g := range s.groups {
			start := g * s.group
			n := min(s.group, len(x)-start)
			var dot [8]int32
			if s.quad {
				var correction int32
				if !s.balanced {
					correction = sums[g] << 3
				}
				dot = quadDot(strip, x[start:start+n], start, s.balanced, correction)
			} else if s.balanced {
				dot = balancedDot(strip, x[start:start+n], start)
			} else if start%16 == 0 {
				width := (n + 15) &^ 15
				l := Left{m: rows, k: n, width: w, pitch: width, data: strip[w*start : w*(start+width)]}
				b := Right{k: n, n: 1, pitch: n, width: 8, data: x[start : start+n]}
				if w != 8 {
					b.sum = sums[g : g+1]
				}
				l.multiply(dot[:rows], &b)
			} else {
				for r := range rows {
					for t := start; t < start+n; t++ {
						v := strip[t/16*w*16+r%w*16+t%16]
						dot[r] += int32(digit(v, w, r/w)) * int32(x[t])
					}
				}
			}
			for r := range rows {
				alpha := scales[i*s.groups+g*rows+r]
				y[r] += float32(float32(dot[r]) * alpha)
			}
		}
		copy(dst[i:i+rows], y[:rows])
	}
}
