package blockdot

import "math"

const pairEntries = 1 << 14

// Near stores one or two nonzeros per word. Within each segment,
// a nonzero at j may pair with another at j+d for 1 <= d <= radius.
type Near struct {
	m, k, radius, span int
	ends, items        []uint32
}

func (a *Near) Bytes() int   { return 4 * (len(a.ends) + len(a.items)) }
func (a *Near) Records() int { return len(a.items) }
func (a *Near) WorkLen() int {
	if len(a.items) == 0 {
		return 0
	}
	return a.k * a.radius
}

// PackNear is lossless on signed bytes. The first two remaining positions
// can be matched greedily whenever their distance is allowed. A segment
// holds at most 16384 right pair entries, so its byte offsets fit in 16 bits.
func PackNear(src []int8, m, k, radius int) (*Near, error) {
	return packNearShift(src, m, k, radius, rawPairShift)
}

func packNearShift(src []int8, m, k, radius int, shift uint) (*Near, error) {
	limit := 1 << (32 - shift)
	if m <= 0 || k <= 0 || k > math.MaxInt32/(128*128) || len(src)/k != m || len(src)%k != 0 ||
		radius <= 0 || radius > limit || limit > pairEntries || uint64(len(src)) > math.MaxUint32 || k > math.MaxInt/4/radius {
		return nil, ErrShape
	}
	span := limit / radius
	g := 1 + (k-1)/span
	if m > (math.MaxInt/4)/(k+g) {
		return nil, ErrShape
	}
	a := &Near{m: m, k: k, radius: radius, span: span, ends: make([]uint32, m*g)}
	// Count exact record space before retaining the encoded values.
	n := 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for j := range g {
			part := row[j*span : min((j+1)*span, k)]
			n += nearCount(part, radius)
			a.ends[i*g+j] = uint32(n)
		}
	}
	a.items = make([]uint32, n)
	lo := 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for j := range g {
			hi := int(a.ends[i*g+j])
			if hi != lo {
				part := row[j*span : min((j+1)*span, k)]
				nearEmit(a.items[lo:hi], part, radius, shift)
			}
			lo = hi
		}
	}
	return a, nil
}

func portableNearCount(src []int8, r int) int {
	last, n := -r-1, 0
	for i, v := range src {
		if v == 0 {
			continue
		}
		if i-last <= r {
			last = -r - 1
		} else {
			n++
			last = i
		}
	}
	return n
}

func portableNearEmit(dst []uint32, src []int8, r int, shift uint) {
	last, n := -r-1, 0
	for i, v := range src {
		if v == 0 {
			continue
		}
		if i-last <= r {
			dst[n-1] += uint32((i-last-1)*len(src))<<shift | uint32(uint8(v))<<8
			last = -r - 1
		} else {
			dst[n] = uint32(i)<<shift | uint32(uint8(v))
			last = i
			n++
		}
	}
}

// Right prepares all permitted pairs once for the whole left operand.
// Only the low half is used by a singleton. An unreachable partner
// may be zero or any valid signed byte.
func (a *Near) Right(x []int8, buf []uint32) error {
	if a == nil || a.k == 0 || len(x) != a.k || len(buf) < a.WorkLen() {
		return ErrShape
	}
	if len(a.items) == 0 {
		return nil
	}
	for start := 0; start < a.k; start += a.span {
		part := x[start:min(start+a.span, a.k)]
		for d := 1; d <= a.radius; d++ {
			n := max(0, len(part)-d)
			if n != 0 {
				nearPairs(part[:n], part[d:], buf[:n])
			}
			for j := n; j < len(part); j++ {
				buf[j] = uint32(uint16(int16(part[j])))
			}
			buf = buf[len(part):]
		}
	}
	return nil
}

func (a *Near) Mul(dst []int32, buf []uint32) error {
	if a == nil || a.k == 0 || len(dst) != a.m || len(buf) < a.WorkLen() {
		return ErrShape
	}
	if len(a.items) == 0 {
		clear(dst)
		return nil
	}
	lo := 0
	if a.k <= a.span {
		for i, v := range a.ends {
			hi := int(v)
			dst[i] = nearRow(a.items[lo:hi], buf)
			lo = hi
		}
		return nil
	}
	g := 1 + (a.k-1)/a.span
	for i := range dst {
		var sum int32
		for j, v := range a.ends[i*g : (i+1)*g] {
			hi := int(v)
			sum += nearRow(a.items[lo:hi], buf[j*a.span*a.radius:])
			lo = hi
		}
		dst[i] = sum
	}
	return nil
}

func scalarPairs(x, y []int8, dst []uint32) {
	for i, v := range x {
		dst[i] = uint32(uint16(int16(v))) | uint32(uint16(int16(y[i])))<<16
	}
}

func scalarNear(items, buf []uint32) int32 {
	var sum int32
	for _, it := range items {
		right := buf[it>>18]
		sum += int32(int8(it))*int32(int16(right)) + int32(int8(it>>8))*int32(int16(right>>16))
	}
	return sum
}
