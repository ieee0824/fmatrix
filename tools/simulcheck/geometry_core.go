package main

// Independent triples, pairs of triples with mixed middle rows, or
// groups of four with a signed transform of the lowest rows.
const (
	plainGeometry   = 1
	diamondGeometry = 2
	octetGeometry   = 4
	geoSpan         = 128
)

type geoQuad [4]int

func (z geoQuad) transform() geoQuad {
	a, b := z[0]+z[1], z[2]+z[3]
	return geoQuad{z[1] + b, b - z[0], z[3] - a, -a - z[2]}
}

func (z geoQuad) inverse() geoQuad {
	z[1], z[3] = -z[1], -z[3]
	z = z.transform()
	z[1], z[3] = -z[1], -z[3]
	return z
}

type geoAnswer [12]int

func (v *geoAnswer) energy(c int) int {
	total := 0
	for _, x := range v[:2*c] {
		total += x * x
	}
	return total
}

func (v *geoAnswer) peak(c int) int {
	maximum := 0
	for _, x := range v[:2*c] {
		maximum = max(maximum, oddAbs(x))
	}
	return maximum
}

func squareNearest(a int) (v geoAnswer) {
	v[0] = centeredOdd(a, 195)
	a = (a - v[0]) / 195
	v[1] = centeredOdd(a, 195)
	v[2] = (a - v[1]) / 195
	return
}

// On a tie we ask for the exact inputs locally. This avoids a second
// global linear statistic while retaining strict energy certification.
func diamondNearest(a, b int) (best geoAnswer, slow, tie bool) {
	var r, s, h [2]int
	for i, z := range [2]int{a, b} {
		r[i] = centeredOdd(z, 164)
		z = (z - r[i]) / 164
		s[i] = centeredOdd(z, 231)
		h[i] = (z - s[i]) / 231
	}
	if oddAbs(r[0]) <= 81 && oddAbs(r[1]) <= 81 && (s[0]^s[1])&1 == 0 {
		return geoAnswer{r[0], r[1], (s[0] + s[1]) / 2, (s[1] - s[0]) / 2, h[0], h[1]}, false, false
	}
	minimum := 1 << 30
	for n0 := -1; n0 <= 1; n0++ {
		for n1 := -1; n1 <= 1; n1++ {
			for k0 := -1; k0 <= 1; k0++ {
				for k1 := -1; k1 <= 1; k1++ {
					v, w := s[0]-n0+231*k0, s[1]-n1+231*k1
					if (v^w)&1 != 0 {
						continue
					}
					u := geoAnswer{r[0] + 164*n0, r[1] + 164*n1, (v + w) / 2, (w - v) / 2, h[0] - k0, h[1] - k1}
					cost := u.energy(2)
					if cost < minimum {
						best, minimum, tie = u, cost, false
					} else if cost == minimum {
						tie = true
					}
				}
			}
		}
	}
	return best, true, tie
}

// For each low displacement the closest middle entries are uniquely
// specified modulo 275. The early-exit radius uses 4*18837 < 75351.
// In a minimizer |n_i| >= 2 cannot occur. Moving two steps toward
// zero saves >=38088 on x while changing three y entries by one
// (cost <=825). Thus the final enumeration covers all 81 possibilities.
func octetNearest(z geoQuad) (best geoAnswer, passes int, tie bool) {
	x := z.inverse()
	var r, q, s geoQuad
	for j, v := range x {
		r[j] = centeredOdd(v, 138)
		if r[j] == 69 {
			r[j] = -69
		}
		q[j] = (v - r[j]) / 138
	}
	q = q.transform()
	for j, v := range q {
		s[j] = centeredOdd(v, 275)
	}
	try := func(n geoQuad) (v geoAnswer) {
		u := n.transform()
		for j := range n {
			v[j] = r[j] + 138*n[j]
			d := s[j] - u[j]
			if d%2 != 0 {
				if d > 0 {
					d -= 275
				} else {
					d += 275
				}
			}
			v[j+4] = d / 2
			v[j+8] = (q[j] - u[j] - d) / 275
		}
		return
	}
	best = try(geoQuad{})
	if best.energy(4) <= 18837 {
		return best, 1, false
	}
	parity := (s[0] ^ s[1] ^ s[2] ^ s[3]) & 1
	var n geoQuad
	for j := range n {
		n[j] = parity ^ (s[j] & 1)
		if r[j] > 0 {
			n[j] = -n[j]
		}
	}
	if v := try(n); v.energy(4) <= 18837 {
		return v, 2, false
	}
	minimum := 1 << 30
	for code := range 81 {
		a := code
		for i := range n {
			n[i], a = a%3-1, a/3
		}
		v := try(n)
		cost := v.energy(4)
		if cost < minimum {
			best, minimum, tie = v, cost, false
		} else if cost == minimum {
			tie = true
		}
	}
	return best, 83, tie
}

func geoPack(c int, x, y, h geoQuad) geoQuad {
	var z geoQuad
	switch c {
	case plainGeometry:
		z[0] = x[0] + 195*(y[0]+195*h[0])
	case diamondGeometry:
		z[0] = x[0] + 164*(y[0]-y[1]+231*h[0])
		z[1] = x[1] + 164*(y[0]+y[1]+231*h[1])
	case octetGeometry:
		z = x.transform()
		for j := range c {
			z[j] += 276*y[j] + 37950*h[j]
		}
	}
	return z
}
