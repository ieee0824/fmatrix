package factorgrid

import "math/bits"

// In eighths of a byte, the variable linear price is
// G = (8*w + 1)*(loss + rolled) + 64*runs. Rounding the bitmap adds
// between 0 and 63, so a deficit of 64 can never be recovered.
type byteRunMask struct {
	g    int64
	mask uint64 // bit d represents g+d
}

func (x byteRunMask) union(y byteRunMask) byteRunMask {
	if x.mask == 0 {
		return y
	}
	if y.mask == 0 {
		return x
	}
	if y.g < x.g {
		x, y = y, x
	}
	// Go drops all bits when the shift is at least 64.
	x.mask |= y.mask << (y.g - x.g)
	return x
}

func (x byteRunMask) has(g int64) bool {
	return g >= x.g && g-x.g < 64 && x.mask>>uint(g-x.g)&1 != 0
}

type byteRunLayer struct {
	capacity, size int
	best           byteRunMask
	cost           [8]byteRunMask
}

func (r *byteRunLayer) advance(prev *byteRunLayer, c, limit int, a int64) {
	r.capacity, r.size = c, runChoices(c, limit)
	r.best = byteRunMask{}
	fresh := prev.best
	fresh.g += 64
	for d := 0; d < r.size; d++ {
		v := fresh
		j := runArity(prev.capacity, runArity(c, d))
		if j >= 0 && j < prev.size {
			v = v.union(prev.cost[j])
		}
		v.g += a * int64(d)
		r.cost[d] = v
		r.best = r.best.union(v)
	}
}

// G determines the reference count modulo 64: the inverse of
// 1+8*w is 1-8*w modulo 64. Only the final mask needs a bit scan.
func (b byteRunModel) target(v byteRunMask, w int) int64 {
	best, target := int64(128), v.g
	for mask := v.mask; mask != 0; mask &= mask - 1 {
		d := int64(bits.TrailingZeros64(mask))
		g := v.g + d
		padding := (-int64(b.base+b.products) - int64(1-8*w)*(g&63)) & 63
		if d+padding < best {
			best, target = d+padding, g
		}
	}
	return target
}

// Store one checkpoint per block and replay the blocks during traceback.
// This uses O(sqrt(m)) layers, not eight 16-byte states per output.
func (b byteRunModel) fixed(path []byte, w, limit int) {
	n := len(b.cap)
	size := 1 << ((bits.Len(uint(n-1)) + 1) / 2)
	check := make([]byteRunLayer, (n+size-1)/size)
	rows := make([]byteRunLayer, size)
	check[0].best.mask = 1
	a := int64(8*w + 1)
	block := func(j int) *byteRunLayer {
		prev := &check[j]
		lo := j * size
		for i, c := range b.cap[lo:min(n, lo+size)] {
			rows[i].advance(prev, c, limit, a)
			prev = &rows[i]
		}
		return prev
	}
	for j := 1; j < len(check); j++ {
		check[j] = *block(j - 1)
	}
	last := len(check) - 1
	target := b.target(block(last).best, w)
	next := -1
	for j := last; j >= 0; j-- {
		if j != last {
			block(j)
		}
		lo := j * size
		for i := min(n, lo+size) - 1; i >= lo; i-- {
			r := &rows[i-lo]
			found := false
			for d := 0; d < r.size; d++ {
				k, g := runArity(r.capacity, d), target
				if next >= 0 && k != next {
					g -= 64
				}
				if r.cost[d].has(g) {
					path[i] = byte(d)
					next, target = k, g-a*int64(d)
					found = true
					break
				}
			}
			if !found {
				panic("byte runs: no predecessor")
			}
		}
	}
	if target != 64 { // the first header
		panic("byte runs: missing initial run")
	}
}
