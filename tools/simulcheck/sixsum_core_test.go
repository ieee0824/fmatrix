package main

import "testing"

func TestSixCarryDistance(t *testing.T) {
	for base := 350; base <= sixLastBase; base += 2 {
		var a []int
		c := sidonWeights()
		for i := range c.count {
			v := c.weights[i][1]
			a = append(a, -v, (base+1)*v)
		}
		sums := map[int]bool{0: true}
		for i, x := range a {
			sums[sidonAbs(x)] = true
			for j, y := range a[:i+1] {
				sums[sidonAbs(x+y)] = true
				if j < i {
					sums[sidonAbs(x-y)] = true
				}
			}
		}
		found := false
		for _, b := range sixBases() {
			if b == base {
				found = true
			}
		}
		if (len(sums) == 7833) != found {
			t.Fatal(base, len(sums), found)
		}
	}
	for _, b := range sixBases() {
		r := sixChoice(1, b)
		var a []int
		for _, v := range r.weight {
			a = append(a, -v, r.c*v)
		}
		seen := map[int]bool{0: true}
		put := func(x int) {
			x = sidonAbs(x)
			if seen[x] {
				t.Fatal("collision", b, x)
			}
			seen[x] = true
		}
		for i, x := range a {
			if x&1 == 0 {
				t.Fatal("even", b, x)
			}
			put(x)
			put(2 * x)
			for _, y := range a[:i] {
				put(x + y)
				put(x - y)
			}
		}
		if len(seen) != 7833 {
			t.Fatal(len(seen))
		}
		// The same six unit carries attain distance six for all three bases.
		if a[2]+a[4]+a[6] != a[0]+a[36]+a[38] {
			t.Fatal("not sharp", b)
		}
	}
}

func TestSixBinary(t *testing.T) {
	r := sixChoice(1, 2)
	// Independent exhaustive check of the two pieces of the binary
	// weight pattern. Test all zero sums, including repetitions at zero.
	var walk func(i, end, sum int, emit func(int))
	walk = func(i, end, sum int, emit func(int)) {
		if i == end {
			emit(sum)
			return
		}
		for a := -1; a <= 1; a++ {
			for b := -1; b <= 1; b++ {
				walk(i+1, end, sum+(r.c*b-a)*r.weight[i], emit)
			}
		}
	}
	first := map[int]int{}
	walk(0, 5, 0, func(x int) { first[x]++ })
	zeros := 0
	walk(5, r.span, 0, func(x int) { zeros += first[-x] })
	if zeros != 1 {
		t.Fatal(zeros)
	}
}

func TestSixIntegerEnvelope(t *testing.T) {
	// Independent dynamic program: exactly n entries in [0,d] with
	// squared sum at most h. Check the entire integer envelope.
	for d := 1; d <= 6; d++ {
		prev := make([]int, 8*d*d+1)
		for n := 1; n <= 8; n++ {
			next := make([]int, len(prev))
			for h := range next {
				for z := 0; z <= d && z*z <= h; z++ {
					next[h] = max(next[h], prev[h-z*z]+z)
				}
				if got := sixTrue(d, n, h); got != next[h] {
					t.Fatal(d, n, h, next[h], got)
				}
			}
			prev = next
		}
	}
}

func TestSixBalanced(t *testing.T) {
	for _, b := range []int{408, 438, 460, 2} {
		r := sixChoice(1, b)
		for n := 0; n <= 1152; n++ {
			for _, x := range []int{0, 712, 1011, 2496, 6 * 1152} {
				costs := sixLargest{x, x, x, x, x, x}
				v := r.bound(n, costs)
				d := 6
				if b == 2 {
					d = 1
				}
				var q [6]int
				for i := 0; i < v.first; i++ {
					q[i%d]++
				}
				s := 0
				for _, z := range q {
					s += z * z
				}
				if v.energy+1 != s || v.radius+1 != q[0] || v.energy >= 1<<24 {
					t.Fatal(b, n, x, v, s, q)
				}
			}
		}
	}
}

func TestSixRankAndCollision(t *testing.T) {
	for _, collision := range []bool{false, true} {
		k := 384
		if collision {
			k = 408
		}
		r := drawRows(rectCase{"six-guard", 1, k, 132, 607})
		b := r.b[0]
		clear(b)
		for l := range k {
			r.a[l] = 1
			if collision {
				for _, j := range []int{1, 2, 3} {
					b[l*132+j] = 1
					b[44+j] = -1
				}
				for _, j := range []int{0, 18, 19} {
					b[l*132+j] = -1
					b[44+j] = 1
				}
			} else {
				for j := range 6 {
					b[l*132+j] = int8(1 - 2*(2*l/k))
				}
				if l < 100 {
					b[l*132+6] = 1
				}
			}
		}
		r.reference()
		p := r.sixPlan(0, r.supports(), 408)
		raw := make([]float32, p.width)
		for i, v := range p.packed {
			raw[i%p.width] += v
		}
		for _, energy := range []bool{false, true} {
			for _, top := range []bool{false, true} {
				limit := p.limit[k:]
				if energy {
					limit = p.energy[k:]
				}
				out := make([]float32, r.n)
				if !p.scalar(out, raw, 0, limit[0], energy) || p.delta[0] != 0 {
					t.Fatal(k, energy, p.score, p.delta, limit)
				}
				var st sixStats
				p.repair(0, 0, out, raw, limit, p.bounds[k:], top, &st)
				if collision {
					if st.dots != 132 || st.passedTop != 0 || p.bounds[k].first != 0 {
						t.Fatal("collision accepted", st, p.bounds[k])
					}
				} else {
					if p.bounds[k].first != 144 || top && (st.passedTop != 1 || st.dots != 0) || !top && st.dots != 3 {
						t.Fatal("isolated", st, p.bounds[k])
					}
				}
				for i, v := range out {
					if v != float32(r.want[0][i]) {
						t.Fatal(i, v, r.want[0][i])
					}
				}
			}
		}
	}
}
