package digitwork

import (
	"math"
	"testing"
)

// Four packed dot products Z=T x+276 y+37950 h. The eight small
// coordinates are the only ones used in the energy and tie checks.
// These are integer reference calculations after the precision check.
const (
	postOctetK      = 1024
	postOctetGroups = 1536 * 1536 / 12
	postOctetLimit  = 18837 // 4E < 75351, verified below
)

type postOctetVec [4]int

func (v postOctetVec) transform() postOctetVec {
	a, b := v[0]+v[1], v[2]+v[3]
	return postOctetVec{v[1] + b, b - v[0], v[3] - a, -a - v[2]}
}

func (v postOctetVec) inverse() postOctetVec {
	// T^-1 = D T D for D=diag(1,-1,1,-1).
	v[1], v[3] = -v[1], -v[3]
	v = v.transform()
	v[1], v[3] = -v[1], -v[3]
	return v
}

func (v postOctetVec) norm2() int {
	return v[0]*v[0] + v[1]*v[1] + v[2]*v[2] + v[3]*v[3]
}

func (v postOctetVec) linear() int {
	return v[0] + 3*v[1] + 9*v[2] + 27*v[3]
}

func postOctetDigits(i, radius int) (v postOctetVec) {
	b := 2*radius + 1
	for j := range v {
		v[j], i = i%b-radius, i/b
	}
	return v
}

func postOctetCenter(v, base int) int {
	r := v % base
	if r < -base/2 {
		r += base
	}
	if r > (base-1)/2 {
		r -= base
	}
	return r
}

type postOctetPoint struct {
	x, y, h postOctetVec
}

func (p postOctetPoint) pack() postOctetVec {
	z := p.x.transform()
	for i := range z {
		z[i] += 276*p.y[i] + 37950*p.h[i]
	}
	return z
}

func (p postOctetPoint) energy() int {
	return p.x.norm2() + p.y.norm2()
}

func (p postOctetPoint) less(other postOctetPoint) bool {
	a, b := p.energy(), other.energy()
	return a < b || (a == b && p.y.linear() < other.y.linear())
}

func postOctetDecode(z postOctetVec) (postOctetPoint, int) {
	// r=center_138(T^-1 Z), q=(Z-Tr)/138, s=center_275(q).
	// Two transforms cost six integer additions/subtractions each.
	r := z.inverse()
	var q, s postOctetVec
	for i, v := range r {
		r[i] = postOctetCenter(v, 138)
		q[i] = (v - r[i]) / 138
	}
	q = q.transform()
	for i, v := range q {
		s[i] = postOctetCenter(v, 275)
	}

	// x=r+138n. For each n choose the unique closest y satisfying
	// 2y=s-Tn+275k. Since |s-Tn|<=140, each |k| is at most one.
	nearest := func(n postOctetVec) (p postOctetPoint) {
		u := n.transform()
		for i := range n {
			p.x[i] = r[i] + 138*n[i]
			d := s[i] - u[i]
			if d%2 != 0 {
				if d > 0 {
					d -= 275
				} else {
					d += 275
				}
			}
			p.y[i] = d / 2
			p.h[i] = (q[i] - u[i] - d) / 275
		}
		return p
	}
	best := nearest(postOctetVec{})
	if best.energy() <= postOctetLimit {
		return best, 1
	}
	// Pick the nearest x with Tn=s mod 2. Modulo 2, T^-1=T=J-I.
	parity := (s[0] ^ s[1] ^ s[2] ^ s[3]) & 1
	var n postOctetVec
	for i := range n {
		n[i] = (s[i] & 1) ^ parity
		if r[i] > 0 {
			n[i] = -n[i]
		}
	}
	if p := nearest(n); p.energy() <= postOctetLimit {
		return p, 2
	}

	// Any |n_i|>=2 can be moved two units toward zero, saving at
	// least 207^2-69^2=38088 in x. Three y entries move by one
	// at a cost <=3*(2*137+1), since a minimizer has |y_j|<=137.
	for j := 0; j < 81; j++ {
		p := nearest(postOctetDigits(j, 1))
		if p.less(best) {
			best = p
		}
	}
	return best, 83
}

func TestPostOctetDecode(t *testing.T) {
	// For two minimizers 2 Delta L = 275 L(Delta k) - L(T Delta n).
	// The second term has size <=2*3*40=240 and |Delta k_i|<=2.
	// Equality implies Delta k=0 by base 3, then Delta n=2v by
	// invertibility mod 2. Verify the remaining balanced-digit test.
	for i := 0; i < 81; i++ {
		v := postOctetDigits(i, 1)
		if v.transform().inverse() != v || (v.norm2() != 0 && v.transform().linear() == 0) {
			t.Fatalf("inverse or tie separation failed at %v", v)
		}
	}
	tie := postOctetPoint{x: postOctetVec{-69, -69, -69, 0}, y: postOctetVec{1, 0, 0, 68}}
	want := postOctetPoint{x: postOctetVec{69, 69, 69, 0}, y: postOctetVec{0, 0, 1, -68}, h: postOctetVec{0, 0, 0, 1}}
	if p, count := postOctetDecode(tie.pack()); p != want || p.energy() != tie.energy() || count != 83 {
		t.Fatalf("tie: got %+v in %d evaluations", p, count)
	}
	// Independent reference: enumerate a wider box and invert 2 mod
	// 275 directly on (Z-Tx)/138. Include both fast exits and ties.
	state := uint32(7331)
	draw := func() int {
		state = 1664525*state + 1013904223
		return int(state%2049) - 1024
	}
	cases := []postOctetPoint{{}, {x: postOctetVec{70}}, tie}
	for j := 0; j < 256; j++ {
		var p postOctetPoint
		for i := range p.x {
			p.x[i], p.y[i], p.h[i] = draw(), draw(), draw()
		}
		cases = append(cases, p)
	}
	exits := [...]int{1, 2, 83}
	for j, original := range cases {
		z := original.pack()
		got, count := postOctetDecode(z)
		if j < len(exits) && count != exits[j] {
			t.Fatalf("case %d used %d evaluations", j, count)
		}
		var best postOctetPoint
		for code := 0; code < 625; code++ {
			var p postOctetPoint
			n := postOctetDigits(code, 2)
			for i := range n {
				p.x[i] = postOctetCenter(original.x[i], 138) + 138*n[i]
			}
			tx := p.x.transform()
			for i := range tx {
				d := (z[i] - tx[i]) / 138
				p.y[i] = postOctetCenter(138*d, 275)
				p.h[i] = (d - 2*p.y[i]) / 275
			}
			if code == 0 || p.less(best) {
				best = p
			}
		}
		if got.pack() != z || got != best {
			t.Fatalf("case %d: got %+v, want %+v", j, got, best)
		}
	}
}

// Convolve in place with weights on three consecutive integers.
// The slice includes two new zero entries at its end.
func postOctetStep(p []float64, a, b, c float64) {
	for i := len(p) - 1; i >= 2; i-- {
		p[i] = a*p[i] + b*p[i-1] + c*p[i-2]
	}
	p[1] = a*p[1] + b*p[0]
	p[0] *= a
}

func TestPostOctetWork(t *testing.T) {
	const K, groups = postOctetK, postOctetGroups
	// Given support W of the common right column, the eight dots
	// are independent sums of W uniform trits. Binomial probabilities
	// are generated downwards, without subtracting small tail masses.
	var bin [K + 1]float64
	bin[K] = math.Pow(2.0/3, K)
	for w := K; w > 0; w-- {
		bin[w-1] = bin[w] * float64(w) / float64(2*(K-w+1))
	}
	var trits, precision [2*K + 1]float64
	trits[0], precision[0] = 1, 1
	var large, second, full float64
	for w := 1; w <= K; w++ {
		postOctetStep(trits[:2*w+1], 1.0/3, 1.0/3, 1.0/3)
		postOctetStep(precision[:2*w+1], 5.0/9, 2.0/9, 2.0/9)
		var p68, p69 float64
		for x := 68; x <= w; x++ {
			p68 += 2 * trits[w+x]
			if x >= 69 {
				p69 += 2 * trits[w+x]
			}
		}
		// E exp(tX) <= exp(w*t^2/3). Gaussian integration gives
		// E exp(u E) <= (1-4wu/3)^-4. Optimize at threshold 18838.
		a := 3 * float64(postOctetLimit+1) / (4 * float64(w))
		tail := math.Exp(4-a) * math.Pow(a/4, 4) // a>4 throughout
		weight := groups * bin[w]
		large += weight * tail
		// If E<=18837, every |x_i|,|y_i|<=137. The first
		// candidate is correct if all |x_i|<=68. If all |y_i|<=67,
		// |2y+Tn|<=137, so Tn=s mod 2 identifies the second one.
		second += weight * (tail + 4*p69)
		full += weight * (tail + 16*p69*p68)
	}
	extra := second + 81*full
	// Each packed input has low contribution at most 276+3.
	// For either sign, |h| +/- hB has masses (5,2,2)/9 at 0,1,2.
	const cutoff = ((1<<25)-2*(K-1)-2*279*K)/37950 + 1
	var rejected float64
	for _, mass := range precision[cutoff:] {
		rejected += 2 * 4 * groups * mass
	}
	t.Logf("large <= %.8g, second <= %.8g, full <= %.8g, extra candidates <= %.8g, precision rejects <= %.8g", large, second, full, extra, rejected)
	if !(large < 8.377 && second < 1045.20 && full < 14.904 && extra < 2253 && cutoff == 870 && rejected < 1.959e-6) {
		t.Fatal("unexpected post-check or decoder cost")
	}
}

// At a fixed positive exponential tilt, use one large coordinate to
// bound the residual tail factor. Given W>=600 and all other coordinates,
// each further admissible point multiplies exp(-theta*overshoot) by
// exp(-theta*a). Convolution cannot increase the maximum point mass.
func postOctetTiltAtom(t float64) float64 {
	u, v := math.Exp(-t), math.Exp(t)
	z := u + 1 + v
	var p [1201]float64
	p[0] = 1
	for w := 1; w <= 600; w++ {
		postOctetStep(p[:2*w+1], u/z, 1/z, v/z)
	}
	var peak float64
	for _, mass := range p {
		peak = math.Max(peak, mass)
	}
	return peak
}

func TestPostOctetErrorBound(t *testing.T) {
	const K, groups = postOctetK, postOctetGroups
	const theta = 9.0 / (8 * K)
	// Difference d=(138n,(275k-Tn)/2), k=Tn mod 2. If the weight
	// of n mod 2 is even, k has the same bits. Otherwise k has the
	// complementary bits. Thus S=|n|^2+|k|^2 is a multiple of 4.
	// Enumerate just S=4. A competing candidate needs d.X>=|d|^2/2
	// for one of the signed directions, including every possible tie.
	roots, shortest := 0, 1<<30
	atom := make(map[int]float64)
	var plain, tilted float64
	for ni := 0; ni < 625; ni++ {
		n := postOctetDigits(ni, 2)
		if n.norm2() > 4 {
			continue
		}
		tn := n.transform()
		for ki := 0; ki < 625; ki++ {
			k := postOctetDigits(ki, 2)
			if n.norm2()+k.norm2() != 4 {
				continue
			}
			var x, y postOctetVec
			allowed := true
			for i := range n {
				if (k[i]-tn[i])%2 != 0 {
					allowed = false
					break
				}
				x[i], y[i] = 138*n[i], (275*k[i]-tn[i])/2
			}
			if !allowed {
				continue
			}
			roots++
			r2 := x.norm2() + y.norm2()
			if r2 < shortest {
				shortest = r2
			}
			mgf, a := 1.0, 0
			for _, d := range [8]int{x[0], x[1], x[2], x[3], y[0], y[1], y[2], y[3]} {
				if d < 0 {
					d = -d
				}
				if d > a {
					a = d
				}
				mgf *= (1 + 2*math.Cosh(theta*float64(d))) / 3
			}
			base := groups * math.Exp(K*math.Log((1+2*mgf)/3)-theta*float64(r2)/2)
			plain += base
			// Under the tilted measure the W success probability
			// is 2*mgf/(1+2*mgf)>=2/3. Bound W<600 by Hoeffding.
			if atom[a] == 0 {
				atom[a] = postOctetTiltAtom(theta * float64(a))
			}
			leftTail := math.Exp(-2 * math.Pow(2.0*K/3-600, 2) / K)
			tilted += base * (leftTail + atom[a]/(-math.Expm1(-theta*float64(a))))
		}
	}
	if roots != 240 || shortest != 75351 || shortest/4 != postOctetLimit {
		t.Fatalf("got %d shortest-shell directions, min squared distance %d", roots, shortest)
	}

	// ||T||<=3 gives ||d||>=136 sqrt(S); hence S>=8 cannot be
	// shortest. Given W<=820, the trit bound (1+2cosh t)/3<=exp(t^2/3)
	// gives exp(-c*S) per direction. Count S=8 without the parity
	// restriction. For S>=12 bound the count by (3 sqrt(S))^8.
	var counts [9]int
	counts[0] = 1
	for i := 0; i < 8; i++ {
		var next [9]int
		for j, count := range counts {
			for v := -2; v <= 2; v++ {
				if j+v*v <= 8 {
					next[j+v*v] += count
				}
			}
		}
		counts = next
	}
	const c = 3.0 * 136 * 136 / (16 * 820)
	ratio := math.Pow(16.0/12, 4) * math.Exp(-4*c)
	outer := float64(counts[8])*math.Exp(-8*c) + 6561*math.Pow(12, 4)*math.Exp(-12*c)/(1-ratio)
	// Pay the event W>820 once per group, never per direction.
	bin := math.Pow(2.0/3, K)
	for w := K; w > 820; w-- {
		outer += bin
		bin *= float64(w) / float64(2*(K-w+1))
	}
	outer *= groups
	t.Logf("first shell <= %.9g, with tilt <= %.9g, outer <= %.9g, wrong groups <= %.9g", plain, tilted, outer, tilted+outer)
	if !(counts[8] == 9328 && plain < 0.04429 && tilted < 0.006141 && outer < 3.713e-6 && tilted+outer < 0.006145) {
		t.Fatal("unexpected octet error bound")
	}
}
