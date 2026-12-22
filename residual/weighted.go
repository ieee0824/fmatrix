package residual

import "math"

// WeightedLeft chooses for every row of a between direct storage and
// its exact difference from the previous row. A nonzero residual at
// inner coordinate t costs weight[t], or one if weight is nil. Linking
// a row costs restore additional units. Ties prefer fewer entries, then
// direct storage. This minimizes that additive objective for these
// directed candidates in O(m*k) time, without constructing a graph.
func WeightedLeft(a []float32, m, k int, weight []uint32, restore uint32) (Left, error) {
	if !size(m, k) || len(a) != m*k || weight != nil && len(weight) != k {
		return Left{}, ErrShape
	}
	s := side{forest: forest{parent: make([]int32, m)}}
	s.offset = make([]uint32, m+1)
	var nz uint32
	for i := range m {
		ok := i > 0
		var direct, delta uint64
		delta = uint64(restore)
		var count, diff uint32
		for t, x := range a[i*k : (i+1)*k] {
			u := math.Float32bits(x)
			if u == 1<<31 || u&0x7fffffff >= 0x7f800000 {
				return Left{}, ErrValue
			}
			w := uint64(1)
			if weight != nil {
				w = uint64(weight[t])
			}
			if x != 0 {
				direct += w
				count++
			}
			if !ok {
				continue
			}
			y := a[(i-1)*k+t]
			if x == y {
				continue
			}
			if !exact(x, y) {
				ok = false
				continue
			}
			delta += w
			diff++
		}
		if ok && (delta < direct || delta == direct && diff < count) {
			s.parent[i] = int32(i)
			count = diff
		}
		nz += count
		s.offset[i+1] = nz
	}
	s.value = make([]float32, nz)
	s.index = make([]uint32, nz)
	var at uint32
	for i, link := range s.parent {
		for t, x := range a[i*k : (i+1)*k] {
			if link != 0 {
				x -= a[(i-1)*k+t]
			}
			if x != 0 {
				s.index[at], s.value[at] = uint32(t), x
				at++
			}
		}
	}
	return Left{m, k, s}, nil
}

// Unpack writes the original m by k left matrix to dst.
func (l Left) Unpack(dst []float32) {
	if len(dst) != l.m*l.k {
		panic(ErrShape)
	}
	l.data.unpack(dst, l.m, l.k, false)
}

// Links reports the number of rows restored from another row.
func (l Left) Links() int {
	n := 0
	for _, v := range l.data.parent {
		if v != 0 {
			n++
		}
	}
	return n
}
