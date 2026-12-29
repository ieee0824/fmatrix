package factorgrid

// The two arrays describe consecutive levels z_(i-1), z_i.
// Two transitions connect four positions 0,1,2,3 with strides
// step and 2*step. Read eight values, compute both levels and
// publish eight values. The first and last groups absorb the
// edge operations that formerly took two additional passes.
func fusedParity(old, cur []int64, d int64) {
	h := len(old)
	if h == 1 {
		overlapParity(old, cur, d)
		return
	}
	for step := 1; step < h; step *= 4 {
		if 2*step == h {
			// One remaining transition. The latest level ends on the
			// opposite side from the case of two remaining transitions.
			for i := 0; i < step; i++ {
				j := i + step
				a, b, c, e := old[i], old[j], cur[i], cur[j]
				if step == 1 {
					c += a
					e += b
				}
				s := c + e
				if d == 1 {
					p, q := s+b, s+a
					old[i], old[j], cur[i], cur[j] = p, q, p+c, q+e
				} else {
					p, q := s+d*b, s+d*a
					old[i], old[j], cur[i], cur[j] = p, q, p+d*c, q+d*e
				}
			}
			return
		}
		for first := 0; first < h; first += 4 * step {
			for i := first; i < first+step; i++ {
				j, k, l := i+step, i+2*step, i+3*step
				a, b, c, e := old[i], old[j], old[k], old[l]
				x, y, z, w := cur[i], cur[j], cur[k], cur[l]
				if step == 1 {
					x += a
					y += b
					z += c
					w += e
				}
				u, v := x+y, z+w
				if d == 1 {
					a, b, c, e = u+b, u+a, v+e, v+c
					u, v = a+c, b+e
					x, y, z, w = u+z, v+w, u+x, v+y
					if 4*step == h {
						a += x
						b += y
						c += z
						e += w
					}
				} else {
					a, b, c, e = u+d*b, u+d*a, v+d*e, v+d*c
					u, v = a+c, b+e
					x, y, z, w = u+d*z, v+d*w, u+d*x, v+d*y
					if 4*step == h {
						a = x + d*a
						b = y + d*b
						c = z + d*c
						e = w + d*e
					}
				}
				old[i], old[j], old[k], old[l] = a, b, c, e
				cur[i], cur[j], cur[k], cur[l] = x, y, z, w
			}
		}
	}
}
