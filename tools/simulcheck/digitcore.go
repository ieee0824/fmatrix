package main

func energyBase(x, y, z int) int {
	// With K<=2047 even the minimum base 65 is safe for every support.
	best, lo, hi := 65, 32, 127
	for lo <= hi {
		m := (lo + hi) / 2
		b := 2*m + 1
		if x+b*(y+b*z) > (1<<24)-512 {
			hi = m - 1
		} else {
			best = b
			lo = m + 1
		}
	}
	return best
}

func centeredOdd(x, base int) int {
	v := x % base
	if v > base/2 {
		v -= base
	}
	if v < -base/2 {
		v += base
	}
	return v
}

// No assumption that the provisional quotients from SIMD are nearest.
// Exact congruence suffices. This path is needed only for non-centered
// residuals, before the squared-norm certificate can be applied.
func centerRow(lo, mid, hi []float32, b int) int64 {
	var total int64
	for i := range hi {
		z := int(lo[i]) + b*(int(mid[i])+b*int(hi[i]))
		x := centeredOdd(z, b)
		p := (z - x) / b
		y := centeredOdd(p, b)
		lo[i], mid[i], hi[i] = float32(x), float32(y), float32((p-y)/b)
		total += int64(x*x + y*y)
	}
	return total
}

func oddAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
