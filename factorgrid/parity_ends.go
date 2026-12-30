package factorgrid

// EndOverlap and FusedOverlap both include the initial and final
// half updates in the boundary transitions. EndOverlap keeps the
// single-transition loop in between as a comparison for fusion.
func endParity(old, cur []int64, d int64) {
	h := len(old)
	if h <= 2 {
		fusedParity(old, cur, d)
		return
	}
	for i := 0; i < h; i += 2 {
		j := i + 1
		a, b := old[i], old[j]
		x, y := a+cur[i], b+cur[j]
		sum := x + y
		cur[i], cur[j] = x, y
		if d == 1 {
			old[i], old[j] = sum+b, sum+a
		} else {
			old[i], old[j] = sum+d*b, sum+d*a
		}
	}
	old, cur = cur, old
	for step := 2; step < h/2; step *= 2 {
		for start := 0; start < h; start += step * 2 {
			end := start + step
			if d == 1 {
				for i := start; i < end; i++ {
					j := i + step
					sum := cur[i] + cur[j]
					old[i], old[j] = sum+old[j], sum+old[i]
				}
			} else {
				for i := start; i < end; i++ {
					j := i + step
					sum := cur[i] + cur[j]
					old[i], old[j] = sum+d*old[j], sum+d*old[i]
				}
			}
		}
		old, cur = cur, old
	}
	for i := 0; i < h/2; i++ {
		j := i + h/2
		x, y := cur[i], cur[j]
		sum := x + y
		if d == 1 {
			a, b := sum+old[j], sum+old[i]
			old[i], old[j] = a, b
			cur[i], cur[j] = a+x, b+y
		} else {
			a, b := sum+d*old[j], sum+d*old[i]
			old[i], old[j] = a, b
			cur[i], cur[j] = a+d*x, b+d*y
		}
	}
}
