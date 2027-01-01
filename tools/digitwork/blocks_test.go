package digitwork

import (
	"math"
	"math/rand"
	"testing"
)

// Two accumulators, one each for even and odd digit positions. The top
// digit must keep d+1 bits. This small test implementation supports 3/4.
type costBlockPlan struct {
	t, d        int
	offset      [4]int
	u, v, probe uint32
	mask        [2]uint32
}

func costNewBlockPlan(t, d int, w [4]int) (p costBlockPlan, ok bool) {
	if d < 1 || t < 3 || t > 4 || d*t > 24 {
		return p, false
	}
	p.t, p.d = t, d
	b := 1 << d
	for j := 0; j < t; j++ {
		if w[j] < 0 || w[j] >= b {
			return p, false
		}
		a := min(b/2-1, b-1-w[j])
		c, m := b-1-a, b-1
		if j == t-1 {
			a, c, m = b, b, 2*b-1
		}
		p.offset[j] = a
		p.u += uint32(a) << (j * d)
		p.v += uint32(c) << (j * d)
		if j != 0 {
			p.probe |= uint32(1) << (j * d)
		}
		p.mask[j&1] |= uint32(m) << ((j &^ 1) * d)
	}
	return p, true
}

func (p costBlockPlan) unpack(z int) (a [2]uint32, ok bool) {
	u, v := uint32(z)+p.u, uint32(z)+p.v
	if (u^v)&p.probe != (p.u^p.v)&p.probe {
		return a, false
	}
	return [2]uint32{u & p.mask[0], (u >> p.d) & p.mask[1]}, true
}

// On failure use this linear form on a directly recomputed block.
// Do not mask individual negative contributions.
func (p costBlockPlan) repair(x [4]int) (a [2]uint32) {
	for j := 0; j < p.t; j++ {
		a[j&1] += uint32(x[j]+p.offset[j]) << ((j &^ 1) * p.d)
	}
	return
}

func costBlockAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func TestCostBlockExhaustive(t *testing.T) {
	// Every allowed (W,x) in every digit including the top digit.
	const d = 2
	const b = 1 << d
	var w, x [4]int
	count := 0
	var enumerate func(int, int, bool)
	enumerate = func(j, z int, fail bool) {
		if j == 4 {
			p, ok := costNewBlockPlan(4, d, w)
			if !ok {
				t.Fatal(w)
			}
			a, pass := p.unpack(z)
			if pass == fail || (pass && a != p.repair(x)) {
				t.Fatal("exhaustive", w, x, z, a, pass, fail)
			}
			count++
			return
		}
		for k := 0; k < b; k++ {
			w[j] = k
			for h := -k; h <= k; h++ {
				x[j] = h
				enumerate(j+1, z+(h<<(d*j)), fail || (j < 3 && k+costBlockAbs(h) >= b))
			}
		}
	}
	enumerate(0, 0, false)
	if count != 65536 {
		t.Fatal(count)
	}
	for _, d := range []int{6, 8} {
		n := 24 / d
		b := 1 << d
		w, x = [4]int{}, [4]int{}
		w[n-1], x[n-1] = b-1, b-1
		p, ok := costNewBlockPlan(n, d, w)
		a, pass := p.unpack((b - 1) << ((n - 1) * d))
		if !ok || !pass || p.repair(x) != a {
			t.Fatal("lost high bit", n, a)
		}
		w[n-1]++
		if _, ok = costNewBlockPlan(n, d, w); ok {
			t.Fatal("accepted W=b", w)
		}
	}
}

func TestCostBlockProduct(t *testing.T) {
	rng := rand.New(rand.NewSource(20270101))
	for _, c := range [][3]int{{3, 224, 1}, {3, 1024, 5}, {4, 224, 4}, {4, 1024, 17}, {4, 2047, 33}} {
		n, k, s := c[0], c[1], c[2]
		d := 24 / n
		b := 1 << d
		if 2*k >= b*b {
			t.Fatal("final carry", c)
		}
		for trial := 0; trial < 128; trial++ {
			var sum [2]uint32
			var bias, want [4]int
			for r := 0; r < s; r++ {
				l := k / s
				if r < k%s {
					l++
				}
				var w, x [4]int
				var z float32
				for i := 0; i < l; i++ {
					y := rng.Intn(3) - 1
					if trial < 4 {
						y = 1
					}
					packed := 0
					for j := 0; j < n; j++ {
						v := rng.Intn(3) - 1
						switch trial {
						case 0:
							v = 1
						case 1:
							v = -1
						case 2:
							v = 2*(j&1) - 1
						case 3:
							v = 2*((r+j)&1) - 1
						}
						w[j] += costBlockAbs(v)
						x[j] += v * y
						packed += v << (d * j)
					}
					z += float32(packed) * float32(y)
				}
				p, ok := costNewBlockPlan(n, d, w)
				if !ok {
					t.Fatal(c, w)
				}
				a, pass := p.unpack(int(z))
				fail := false
				direct := 0
				for j := 0; j < n; j++ {
					fail = fail || (j < n-1 && w[j]+costBlockAbs(x[j]) >= b)
					direct += x[j] << (d * j)
					bias[j] += l - p.offset[j]
					want[j] += x[j]
				}
				if direct != int(z) || pass == fail || (pass && a != p.repair(x)) {
					t.Fatal(c, trial, r, z, direct, w, x, pass, fail)
				}
				if !pass {
					a = p.repair(x)
				}
				for q, v := range a {
					sum[q] += v
				}
			}
			for j := 0; j < n; j++ {
				sum[j&1] += uint32(bias[j]) << ((j &^ 1) * d)
			}
			for j := 0; j < n; j++ {
				got := int((sum[j&1]>>((j&^1)*d))&uint32(b*b-1)) - k
				if got != want[j] {
					t.Fatal(c, trial, j, sum, want, got)
				}
			}
		}
	}
}

func TestCostBlockQuotients(t *testing.T) {
	rng := rand.New(rand.NewSource(20270102))
	for _, c := range [][4]int{{3, 322, 160, 20647}, {4, 76, 37, 4827}, {5, 32, 15, 1984}, {6, 18, 8, 1073}} {
		n, b, l, kmax := c[0], c[1], c[2], c[3]
		weight := 0
		for j := 0; j < n; j++ {
			weight = b*weight + 1
		}
		if l*weight > 1<<24 || (1<<31-1)/weight != kmax {
			t.Fatal(c, weight)
		}
		for j, d := 1, b; j < n; j, d = j+1, d*b {
			z := float64(l * weight)
			u := float64(float32(1) / float32(d))
			_, e := math.Frexp(z * u)
			err := z*math.Abs(1-float64(d)*u) + math.Ldexp(float64(d), e-25)
			gap := float64(d)/2 - float64(l*((d-1)/(b-1)))
			if e > 21 || err >= gap {
				t.Fatal(c, d, e, err, gap)
			}
		}
		for trial := 0; trial < 64; trial++ {
			var q [7]int32
			var want [6]int
			for left := 1024; left > 0; left -= l {
				length := min(l, left)
				z := 0
				for j := n - 1; j >= 0; j-- {
					x := rng.Intn(2*length+1) - length
					if trial == 0 {
						x = length
					}
					if trial == 1 {
						x = -length
					}
					z = b*z + x
					want[j] += x
				}
				q[0] += int32(z)
				for j, d := 1, b; j < n; j, d = j+1, d*b {
					u := float32(1) / float32(d)
					q[j] += int32(math.RoundToEven(float64(float32(float32(z) * u))))
				}
			}
			for j := 0; j < n; j++ {
				got := q[j] - int32(b)*q[j+1]
				if int(got) != want[j] {
					t.Fatal(c, q, j, got, want)
				}
			}
		}
	}
}

func TestCostBlockTail(t *testing.T) {
	tail := func(l, b int) float64 {
		p := make([]float64, 2*l+1)
		p[0] = 1
		for i := 1; i <= l; i++ {
			for j := 2 * i; j >= 0; j-- {
				v := 5 * p[j]
				if j >= 1 {
					v += 2 * p[j-1]
				}
				if j >= 2 {
					v += 2 * p[j-2]
				}
				p[j] = v / 9
			}
		}
		s := 0.0
		for j := b; j < len(p); j++ {
			s += p[j]
		}
		return 2 * s
	}
	for _, c := range [][4]int{{384, 224, 384, 4}, {1024, 1024, 1024, 17}, {1024, 1024, 1024, 19}} {
		m, k, n, s := c[0], c[1], c[2], c[3]
		p := float64(((m + 3) / 4) * n)
		q, r := k/s, k%s
		fail, mac := 0.0, 0.0
		for j, count := range []int{s - r, r} {
			l := q + j
			d := 3 * p * float64(count) * tail(l, 64)
			fail += d
			mac += d * float64(4*l)
		}
		t.Logf("M K N blocks=%v, expected bad groups <= %.9f, extra MAC <= %.6f", c, fail, mac)
		if s == 4 && math.Abs(fail-16.8470290708) > 1e-8 {
			t.Fatal(fail)
		}
	}
}
