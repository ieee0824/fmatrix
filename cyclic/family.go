package cyclic

import (
	"math"
	"unsafe"
)

// Family stores one normalized pulse per row of A or per column of B.
// It owns its storage and can be used concurrently after construction.
type Family struct {
	k     uint32
	left  bool
	peak  int64
	items []signal
}

// NewLeft takes one pulse per row of an m by k matrix.
func NewLeft(k int, rows []Pulse) (*Family, error) { return makeFamily(k, len(rows), true, rows, nil) }

// NewRight takes one pulse per column of a k by n matrix.
func NewRight(k int, cols []Pulse) (*Family, error) {
	return makeFamily(k, len(cols), false, cols, nil)
}

// PackLeft detects the exact pulse of each row in row-major A.
func PackLeft(src []int32, m, k int) (*Family, error) {
	if !dimension(k) || !dimension(m) || len(src)/k != m || len(src)%k != 0 {
		return nil, ErrShape
	}
	return makeFamily(k, m, true, nil, src)
}

// PackRight detects the exact pulse of each column in row-major B.
func PackRight(src []int32, k, n int) (*Family, error) {
	if !dimension(k) || !dimension(n) || len(src)/k != n || len(src)%k != 0 {
		return nil, ErrShape
	}
	return makeFamily(k, n, false, nil, src)
}

func makeFamily(k, count int, left bool, pulses []Pulse, src []int32) (*Family, error) {
	if !dimension(k) || !dimension(count) {
		return nil, ErrShape
	}
	f := &Family{k: uint32(k), left: left, items: make([]signal, count)}
	for i := range f.items {
		var x Pulse
		if src == nil {
			x = pulses[i]
		} else {
			start, stride := i, count
			if left {
				start, stride = i*k, 1
			}
			var ok bool
			x, ok = detect(src[start:], k, stride)
			if !ok {
				return nil, ErrPulse
			}
		}
		s, bound, err := normalize(x, f.k, left)
		if err != nil {
			return nil, err
		}
		f.items[i] = s
		f.peak = max(f.peak, bound)
	}
	return f, nil
}

// Bytes counts the retained backing array, excluding the Family header.
func (f *Family) Bytes() int64 { return int64(cap(f.items)) * int64(unsafe.Sizeof(signal{})) }

// Plan holds references to independently prepared inputs.
type Plan struct{ a, b *Family }

// Prepare certifies that every dot product fits int64 using
// k*maxabs(A)*maxabs(B). This sufficient condition can reject inputs
// whose products are small because of cancellation.
func Prepare(a, b *Family) (Plan, error) {
	if a == nil || b == nil || !a.left || b.left || a.k == 0 || a.k != b.k {
		return Plan{}, ErrShape
	}
	if a.peak > 0 && b.peak > math.MaxInt64/a.peak/int64(a.k) {
		return Plan{}, ErrRange
	}
	return Plan{a, b}, nil
}

// Dims gives the outer and inner dimensions of this product.
func (p Plan) Dims() (m, k, n int) {
	if p.a == nil {
		return 0, 0, 0
	}
	return len(p.a.items), int(p.a.k), len(p.b.items)
}
