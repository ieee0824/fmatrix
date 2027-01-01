package digitwork

import (
	"math"
	"testing"
)

// Independent checks for docs/LOCAL_GRAM.md. A group contains g triples.
// Vectors use the order (x_0,...,x_{g-1},y_0,...,y_{g-1}).
type localGramSpec struct {
	name                           string
	g                              int
	b, c                           [4]int64
	limit, scale, first, far, minD int64
	shells                         map[int64]int
}

var localGramSpecs = []localGramSpec{
	{"square", 2, [4]int64{73, 127}, [4]int64{123, 59},
		28, 194, 872, 1024, 760518, map[int64]int{20: 3, 21: 3, 22: 1, 23: 2}},
	{"diamond", 2, [4]int64{115, 85}, [4]int64{-40, -114},
		40, 162, 864, 1024, 747828, map[int64]int{28: 5, 30: 2, 32: 1, 38: 1}},
	{"octet", 4, [4]int64{-21835, -32532, -17375, 10261}, [4]int64{-28057, 19303, -2198, -8526},
		64, 136, 913, 1088, 834355, map[int64]int{44: 5, 48: 5, 52: 5, 56: 8, 60: 6}},
}

type localGramDir struct {
	x    [8]int64
	h    [4]int64
	s, d int64 // parameter length squared and actual length squared
}

func (p localGramSpec) check(x [8]int64, h [4]int64) (v int64) {
	for i := 0; i < p.g; i++ {
		v += p.b[i]*x[p.g+i] + p.c[i]*h[i]
	}
	return v
}

// Twice the change in (x,y), so parity can be checked after joining.
func (p localGramSpec) twice(n, k [4]int64) (v [8]int64) {
	switch p.name {
	case "square":
		for i := 0; i < 2; i++ {
			v[i], v[2+i] = 390*n[i], 390*k[i]-2*n[i]
		}
	case "diamond":
		a, b := 231*k[0]-n[0], 231*k[1]-n[1]
		v[0], v[1], v[2], v[3] = 328*n[0], 328*n[1], a+b, b-a
	case "octet":
		for i := 0; i < 4; i++ {
			v[i], v[4+i] = 276*n[i], 275*k[i]
			for j := 0; j < i; j++ {
				v[4+i] += n[j]
			}
			for j := i + 1; j < 4; j++ {
				v[4+i] -= n[j]
			}
		}
	}
	return v
}

func (p localGramSpec) directions() (out []localGramDir) {
	var vectors [][4]int64
	var visit func(int, [4]int64, int64)
	visit = func(i int, v [4]int64, s int64) {
		if i == p.g {
			vectors = append(vectors, v)
			return
		}
		for a := int64(-7); a <= 7; a++ { // S<64
			if s+a*a < p.limit {
				v[i] = a
				visit(i+1, v, s+a*a)
			}
		}
	}
	visit(0, [4]int64{}, 0)

	// Join on 2 Delta H mod 2^(4g+1). Retain every vector per key.
	mask := int64(1)<<(4*p.g+1) - 1
	var zero [4]int64
	right := make(map[int64][][4]int64)
	for _, k := range vectors {
		var h2 [4]int64
		for i := range k {
			h2[i] = -2 * k[i]
		}
		key := (-p.check(p.twice(zero, k), h2)) & mask
		right[key] = append(right[key], k)
	}
	for _, n := range vectors {
		key := p.check(p.twice(n, zero), zero) & mask
	next:
		for _, k := range right[key] {
			var a localGramDir
			for i := range n {
				a.s += n[i]*n[i] + k[i]*k[i]
				a.h[i] = -k[i]
			}
			if a.s == 0 || a.s >= p.limit {
				continue
			}
			for i, v := range p.twice(n, k) {
				if v%2 != 0 || (a.d == 0 && v < 0) {
					continue next
				}
				a.x[i] = v / 2
				a.d += a.x[i] * a.x[i]
			}
			out = append(out, a)
		}
	}
	return out
}

func (p localGramSpec) zeroObservation(a localGramDir) bool {
	x, h := a.x, a.h
	switch p.name {
	case "square":
		return x[0]+195*(x[2]+195*h[0]) == 0 && x[1]+195*(x[3]+195*h[1]) == 0
	case "diamond":
		return x[0]+164*(x[2]-x[3])+37884*h[0] == 0 && x[1]+164*(x[2]+x[3])+37884*h[1] == 0
	default:
		tx := [4]int64{x[1] + x[2] + x[3], -x[0] + x[2] + x[3], -x[0] - x[1] + x[3], -x[0] - x[1] - x[2]}
		for i, v := range tx {
			if v+276*x[4+i]+37950*h[i] != 0 {
				return false
			}
		}
		return true
	}
}

func localGramAbs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

func (p localGramSpec) guard(G [8][8]int64, w int64, x [8]int64, dirs []localGramDir) bool {
	var L, E int64
	for i, row := range G {
		var sum int64
		for _, v := range row {
			sum += localGramAbs(v)
		}
		if sum > L {
			L = sum
		}
		E += x[i] * x[i]
	}
	within := func(r int64) bool {
		t := 2*r - L - w
		return t > 0 && t*t > 4*E
	}
	if within(p.first) {
		return true
	}
	if !within(p.far) {
		return false
	}
	for _, a := range dirs {
		var projection, Q int64
		for i, v := range a.x {
			projection += v * x[i]
			for j, u := range a.x {
				Q += v * G[i][j] * u
			}
		}
		t := a.d - localGramAbs(projection)
		if t <= 0 || t*t <= w*Q {
			return false
		}
	}
	return true
}

func TestLocalGramDirections(t *testing.T) {
	for _, p := range localGramSpecs {
		t.Run(p.name, func(t *testing.T) {
			dirs := p.directions()
			hist := map[int64]int{}
			minD := int64(1 << 60)
			for _, a := range dirs {
				hist[a.s]++
				if a.d < minD {
					minD = a.d
				}
				if !p.zeroObservation(a) || a.d == 0 || a.d > 1200000 {
					t.Fatalf("unexpected difference %+v", a)
				}
				// Put this difference in the last slot. It is invisible
				// in the entire 64-bit check, even though X differs.
				if uint64(p.check(a.x, a.h))<<(64-4*p.g) != 0 {
					t.Fatalf("not a check collision: %+v", a)
				}
				// Realize each row by |v| copies of sign(v), followed
				// by zeros, and choose a column of 1024 ones.
				var G [8][8]int64
				for i, v := range a.x {
					if localGramAbs(v) > 1024 {
						t.Fatal("row out of range")
					}
					for j, u := range a.x {
						q := localGramAbs(v)
						if localGramAbs(u) < q {
							q = localGramAbs(u)
						}
						if v*u < 0 {
							q = -q
						}
						G[i][j] = q
					}
				}
				if p.guard(G, 1024, [8]int64{}, dirs) {
					t.Fatalf("missed collision %+v", a)
				}
			}
			if minD != p.minD || p.first*p.first > minD || p.far*p.far > p.scale*p.scale*p.limit || len(hist) != len(p.shells) {
				t.Fatalf("min D=%d, counts=%v", minD, hist)
			}
			for s, n := range p.shells {
				if hist[s] != n {
					t.Fatalf("S=%d: got %d, want %d", s, hist[s], n)
				}
			}
			// Exactly on the first bound. The more precise checks pass.
			var G [8][8]int64
			for i := 0; i < 2*p.g; i++ {
				G[i][i] = p.first
			}
			if !p.guard(G, p.first, [8]int64{}, dirs) {
				t.Fatal("lost second pass")
			}
		})
	}
}

// Expected number of groups whose guard fails with the TRUE candidate.
// Independent uniform trits only. Float64 evaluates analytic upper bounds.
func TestLocalGramWork(t *testing.T) {
	const K = 1024
	for _, p := range localGramSpecs {
		groups := float64(512 * 1536 / p.g)
		dim := 2 * p.g
		tau, r, t0 := 0.12, 175.0, 0.173
		if dim == 8 {
			tau, r, t0 = 0.13, 176, 0.119
		}
		var near float64
		for _, a := range p.directions() {
			root := math.Sqrt(float64(a.d))
			var mass func(int, float64) float64
			mass = func(i int, v float64) float64 {
				if i > dim {
					return math.Exp(tau * v * v)
				}
				c := 1.0
				if i < dim {
					c = float64(a.x[i]) / root
				}
				return (mass(i+1, v-c) + mass(i+1, v) + mass(i+1, v+c)) / 3
			}
			near += 2 * groups * math.Exp(K*math.Log(mass(0, 0))-2*tau*root)
		}
		// W is the support size of the right column. Conditional on
		// W=w, the 2g true coordinates are independent trit sums.
		g := float64(p.g)
		bin := math.Pow(2.0/3, K)
		var energy float64
		for w := K; w > 0; w-- {
			a := 3 * r * r / (4 * float64(w))
			energy += groups * bin * math.Exp(g-a) * math.Pow(a/g, g)
			bin *= float64(w) / float64(2*(K-w+1))
		}
		f := (1 + 2*math.Cosh(t0)) / 3
		z := 2 * math.Exp(t0)
		m := (1 + z*math.Pow(f, float64(dim-1))) * (1 + z) / 9
		signs := dim * (1 << (dim - 1))
		rows := groups * float64(signs) * math.Exp(K*math.Log(m)-2*t0*(float64(p.far)-r))
		total := near + energy + rows
		t.Logf("%s near %.10g, energy %.10g, row sums %.10g, total %.10g", p.name, near, energy, rows, total)
		bound := map[string]float64{"square": 0.000069, "diamond": 0.000677, "octet": 0.000272}
		if !(total > 0 && total < bound[p.name]) {
			t.Fatal("unexpected guard bound")
		}
	}
}
