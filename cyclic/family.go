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
func NewLeft(k int, rows []Pulse) (*Family, error) {
	return makeFamily(k, len(rows), true, rows, nil, nil)
}

// NewRight takes one pulse per column of a k by n matrix.
func NewRight(k int, cols []Pulse) (*Family, error) {
	return makeFamily(k, len(cols), false, cols, nil, nil)
}

// PackLeft detects the exact pulse of each row in row-major A.
func PackLeft(src []int32, m, k int) (*Family, error) {
	return pack(src, m, k, true, nil)
}

// PackRight detects the exact pulse of each column in row-major B.
func PackRight(src []int32, k, n int) (*Family, error) {
	return pack(src, n, k, false, nil)
}

// PackLeftWithBitmap is PackLeft with a single pass over the dense
// input. At least BitmapLen(k) uint32 scratch words are required.
// Scratch need not start clear and is not retained.
func PackLeftWithBitmap(src []int32, m, k int, work []uint32) (*Family, error) {
	if len(work) < BitmapLen(k) {
		return nil, ErrShape
	}
	return pack(src, m, k, true, work)
}

// PackRightWithBitmap is PackRight with one temporary bitmap reused
// across all columns. The scratch requirements match PackLeftWithBitmap.
func PackRightWithBitmap(src []int32, k, n int, work []uint32) (*Family, error) {
	if len(work) < BitmapLen(k) {
		return nil, ErrShape
	}
	return pack(src, n, k, false, work)
}

func pack(src []int32, count, k int, left bool, work []uint32) (*Family, error) {
	if !dimension(k) || !dimension(count) || len(src)/k != count || len(src)%k != 0 {
		return nil, ErrShape
	}
	return makeFamily(k, count, left, nil, src, work)
}

func makeFamily(k, count int, left bool, pulses []Pulse, src []int32, work []uint32) (*Family, error) {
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
			if work != nil {
				x, ok = detectBits(src[start:], k, stride, work)
			} else {
				x, ok = detect(src[start:], k, stride)
			}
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
