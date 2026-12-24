package cyclic

// Following the left table in steps of left forces right steps of
// a*left mod m. Use the shorter direction on the right. cost counts
// all run boundaries crossed over the closed cycles, including wraps.
type stride struct {
	left, right uint32
	backward    bool
	cost        uint64
}

// m>1, 0<a<m, gcd(a,m)=1. The convergent denominators of a/m
// contain every strict improvement of the distance to a multiple
// of m. Only those can minimize the weighted sum with positive
// weights. Reflect a first so denominators strictly increase.
func sharedStride(m, a uint32, x, y int) stride {
	back := a > m-a
	if back {
		a = m - a
	}
	score := func(c, e uint32) uint64 { return uint64(c)*uint64(x) + uint64(e)*uint64(y) }
	best := stride{1, a, back, score(1, a)}
	u, v := uint32(0), uint32(1)
	for a > 1 {
		q := m / a
		m, a = a, m-q*a
		u, v = v, u+q*v
		back = !back
		if uint64(v)*uint64(x) >= best.cost {
			break
		}
		if candidate := score(v, a); candidate < best.cost {
			best = stride{v, a, back, candidate}
		}
	}
	return best
}
