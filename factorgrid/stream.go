package factorgrid

// triangle returns row i in a packed triangular scratch table.
func triangle(a []int64, i int) []int64 {
	start := i * (i + 1) / 2
	return a[start : start+i+1]
}

// Stream the same intervals as inclusion.down without a retained
// list of runs or a (k+1)*(r+1) binomial table. Offset, stack and
// tri all belong to this caller. The control stack holds the number
// of points at each depth, also the next child of the parent.
func streamDown(x, offset, stack, tri []int64, k int) {
	r := len(offset) - 1
	for a := 0; a <= r; a++ {
		z := triangle(tri, a)
		z[0], z[a] = 1, 1
		if a >= 2 {
			prev := triangle(tri, a-1)
			for t := 1; t < a; t++ {
				z[t] = prev[t-1] + prev[t]
			}
		}
	}
	z := triangle(tri, r)
	stack[0] = int64(k)
	depth, enter := 0, true
	for {
		a := r - depth
		n := stack[depth]
		off := offset[depth:]
		if a == 1 {
			u := x[off[1] : off[1]+n]
			s := u[0]
			for _, v := range u[1:] {
				s += v
			}
			x[off[0]] = s
			z[0], z[1] = 1, n
		} else {
			if enter {
				copy(z, triangle(tri, a))
				b := x[off[a]]
				for t := 0; t < a; t++ {
					v := x[off[t] : off[t]+z[t]]
					for i := range v {
						v[i] = b
					}
				}
				stack[depth+1] = int64(a)
			} else {
				// The child has restored z[0:a] to C(j,0:a). Restore
				// offsets one at a time, after taking the displaced source.
				for t := 0; t < a; t++ {
					src, dst := off[t+1], off[t]
					s, d := x[src:src+z[t]], x[dst:dst+z[t]]
					for i, v := range s {
						d[i] += v
					}
					off[t+1] -= z[t+1]
				}
				for t := a; t > 0; t-- {
					z[t] += z[t-1]
				}
				stack[depth+1]++
			}
			if stack[depth+1] < n {
				for t := 1; t <= a; t++ {
					off[t] += z[t]
				}
				depth++
				enter = true
				continue
			}
		}
		if depth == 0 {
			return
		}
		depth--
		enter = false
	}
}

// Recreate the intervals in reverse. Each parent keeps one row
// of binomial coefficients. Inverting the Pascal recurrence needs
// only subtraction, with the smaller index processed first.
func streamUp(x, offset, stack, tri []int64, k int) {
	r := len(offset) - 1
	top := triangle(tri, r)
	top[0] = int64(len(x)) - offset[0]
	for t := 1; t <= r; t++ {
		top[t] = offset[t-1] - offset[t]
	}
	stack[0] = int64(k)
	depth, enter := 0, true
	for {
		a := r - depth
		n := stack[depth]
		off := offset[depth:]
		if a == 1 {
			s := x[off[0]]
			u := x[off[1] : off[1]+n]
			for i := range u {
				u[i] += s
			}
		} else {
			z := triangle(tri, a)
			if enter {
				stack[depth+1] = n
			} else {
				for t := 1; t <= a; t++ {
					off[t] -= z[t]
				}
			}
			if stack[depth+1] > int64(a) {
				stack[depth+1]--
				for t := 1; t <= a; t++ {
					z[t] -= z[t-1]
				}
				for t := a - 1; t >= 0; t-- {
					off[t+1] += z[t+1]
					src, dst := off[t], off[t+1]
					s, d := x[src:src+z[t]], x[dst:dst+z[t]]
					for i, v := range s {
						d[i] += v
					}
				}
				copy(triangle(tri, a-1), z)
				depth++
				enter = true
				continue
			}
			s := x[off[a]]
			for t := a - 1; t >= 0; t-- {
				for _, v := range x[off[t] : off[t]+z[t]] {
					s += v
				}
			}
			x[off[a]] = s
		}
		if depth == 0 {
			return
		}
		depth--
		enter = false
	}
}
