package factorgrid

import "math/bits"

// Extend the physically possible portion of a profile by its finite
// Newton series. The highest nonzero forward difference at 0 is an
// upper bound on the number of arbitrary integral differences needed
// to reach a constant sequence. No division or floating point is used.
func centerContinuation(f []int64, upper int) (*[129]int64, int) {
	var work, right [65]int64
	copy(work[:upper+1], f)
	degree := 0
	for h := 0; h <= upper; h++ {
		right[h] = work[0]
		if work[0] != 0 {
			degree = h
		}
		for i := 0; i < upper-h; i++ {
			work[i] = work[i+1] - work[i]
		}
	}
	table := new([129]int64)
	table[64] = right[0]
	left := right
	for i := 1; i <= 64; i++ {
		for h := 0; h < degree; h++ {
			right[h] += right[h+1]
		}
		for h := degree - 1; h >= 0; h-- {
			left[h] -= left[h+1]
		}
		table[64+i], table[64-i] = right[0], left[0]
	}
	return table, degree
}

type centerNewton struct {
	centerStride
	remaining int
}

func (k centerNewton) take(bit int) cutKernel {
	k.centerStride = k.move(bit)
	k.remaining--
	return k
}
func (k centerNewton) close(x, y []centerLabel) {
	if k.remaining > 0 {
		k.centerStride.close(x, y)
		return
	}
	c := k.c
	if !c.spend(1) {
		return
	}
	// All intermediate arguments starting at zero lie in [-64,64]:
	// the sum of absolute strides is at most the number of raw bits.
	var sum wire
	for _, v := range y {
		sum = c.add(sum, v.value)
	}
	sum = c.scale(sum, k.table[64])
	for i := range x {
		x[i].value = c.add(x[i].value, sum)
	}
}

func (c *centerCompiler) newton(f []int64) (*Centered, error) {
	maxSize := func(side []centerLabel, base uint64) int {
		z := 0
		for _, x := range side {
			z = max(z, bits.OnesCount64(x.mask^base))
		}
		return z
	}
	upper := min(maxSize(c.rows, c.p), maxSize(c.cols, c.q))
	table, degree := centerContinuation(f, upper)
	k, ok := c.bundle().(centerStride)
	if !ok {
		k = centerStride{c: c, base: 64 + bits.OnesCount64(c.p&c.q), step: new([64]int)}
		for i := range k.step {
			k.step[i] = c.shift(uint64(1) << i)
		}
	}
	k.table = table
	return c.cutDegree(centerNewton{k, degree}, degree)
}
