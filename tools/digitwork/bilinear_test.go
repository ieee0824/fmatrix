package digitwork

import "testing"

// A is m x k, packed B is k x h. h is the number of packed columns.
// Count a length-l dot product as l multiplications and l-1 additions.
// The parent retains one buffer for each of the two inputs and the product.
type packedStrassenWork struct {
	mul, dotAdd, left, right, combine, scratch int64
}

func packedStrassenCount(m, k, h int64, depth int) packedStrassenWork {
	if depth == 0 {
		return packedStrassenWork{mul: m * k * h, dotAdd: m * (k - 1) * h}
	}
	if m%2 != 0 || k%2 != 0 || h%2 != 0 {
		panic("unaligned block")
	}
	x := packedStrassenCount(m/2, k/2, h/2, depth-1)
	return packedStrassenWork{
		mul: 7 * x.mul, dotAdd: 7 * x.dotAdd,
		left: 5*m*k/4 + 7*x.left, right: 5*k*h/4 + 7*x.right,
		combine: 2*m*h + 7*x.combine,
		scratch: (m*k+k*h+m*h)/4 + x.scratch,
	}
}

func TestPackedStrassenAccounting(t *testing.T) {
	for _, c := range []struct {
		m, k, h int64
		depth   int
		want    packedStrassenWork
	}{
		{384, 224, 192, 1, packedStrassenWork{14450688, 14321664, 107520, 53760, 147456, 50688}},
		{384, 112, 128, 1, packedStrassenWork{4816896, 4730880, 53760, 17920, 98304, 26624}},
		{384, 224, 128, 1, packedStrassenWork{9633792, 9547776, 107520, 35840, 98304, 40960}},
		{1024, 1024, 512, 1, packedStrassenWork{469762048, 468844544, 1310720, 655360, 1048576, 524288}},
		{1024, 1024, 512, 2, packedStrassenWork{411041792, 409436160, 3604480, 1802240, 2883584, 655360}},
		{1024, 1024, 512, 3, packedStrassenWork{359661568, 356851712, 7618560, 3809280, 6094848, 688128}},
		{1024, 1024, 512, 4, packedStrassenWork{314703872, 309786624, 14643200, 7321600, 11714560, 696320}},
	} {
		got := packedStrassenCount(c.m, c.k, c.h, c.depth)
		if got != c.want {
			t.Fatalf("m=%d k=%d h=%d depth=%d got %+v want %+v", c.m, c.k, c.h, c.depth, got, c.want)
		}
		t.Logf("m=%d k=%d h=%d depth=%d mul=%d dotAdd=%d linear=%d scratchWords=%d",
			c.m, c.k, c.h, c.depth, got.mul, got.dotAdd, got.left+got.right+got.combine, got.scratch)
	}
}

// Row-major 2 by 2 blocks. All 7 leaves, 4 partial combinations and
// 4 outputs are bilinear. Probing pairs of unit vectors recovers all
// their coefficients. Parentheses matter for the intermediate bound.
func packedStrassenStep(x, y [4]int64) [15]int64 {
	a, b, c, d := x[0], x[1], x[2], x[3]
	e, f, g, h := y[0], y[1], y[2], y[3]
	p1, p2, p3 := (a+d)*(e+h), (c+d)*e, a*(f-h)
	p4, p5, p6, p7 := d*(g-e), (a+b)*h, (c-a)*(e+f), (b-d)*(g+h)
	u, v := p1+p4, p1-p2
	w, z := u-p5, v+p3
	return [15]int64{p1, p2, p3, p4, p5, p6, p7, u, w, v, z, w + p7, p3 + p5, p2 + p4, z + p6}
}

func packedStrassenAbs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func TestPackedStrassenIntermediateBound(t *testing.T) {
	var weights [15]int64
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			var x, y [4]int64
			x[i], y[j] = 1, 1
			got := packedStrassenStep(x, y)
			for l, v := range got {
				weights[l] += packedStrassenAbs(v)
			}
			var want [4]int64
			if i%2 == j/2 {
				want[(i/2)*2+j%2] = 1
			}
			for l, v := range want {
				if got[11+l] != v {
					t.Fatalf("basis (%d,%d) output %d got %d want %d", i, j, l, got[11+l], v)
				}
			}
		}
	}
	if weights != [15]int64{4, 2, 2, 2, 2, 4, 4, 4, 4, 4, 4, 2, 2, 2, 2} {
		t.Fatalf("absolute coefficient totals %v", weights)
	}
	// At depth d, 4^d products per leaf position, k/2^d positions.
	const limit int64 = 1 << 24
	for _, c := range []struct {
		k, radix, digits, depth int64
		safe                    bool
	}{
		{2046, 4096, 2, 1, true}, {2048, 4096, 2, 1, false},
		{126, 256, 3, 1, true}, {128, 256, 3, 1, false},
		{1024, 4096, 2, 1, true}, {1024, 4096, 2, 2, false},
		{1024, 3072, 2, 2, true}, {1024, 2048, 2, 3, false},
		{1024, 2047, 2, 3, true}, {1024, 1023, 2, 4, true},
	} {
		s := int64(0)
		for j := int64(0); j < c.digits; j++ {
			s = s*c.radix + 1
		}
		w := (c.k << c.depth) * s
		if (w <= limit) != c.safe {
			t.Fatalf("bound %+v got %d", c, w)
		}
		if !c.safe {
			continue
		}
		// All-one inputs follow the chain p1,p1,... and attain w.
		u, v := float32(1), float32(s)
		for j := int64(0); j < c.depth; j++ {
			u, v = u+u, v+v
		}
		var sum float32
		for j := int64(0); j < c.k>>c.depth; j++ {
			sum += u * v
			if int64(sum) != (j+1)*(1<<(2*c.depth))*s {
				t.Fatalf("inexact partial at %d for %+v", j, c)
			}
		}
		if int64(sum) != w {
			t.Fatalf("all-one leaf got %g want %d", sum, w)
		}
	}
}

// Odd-radix balanced remainder. Go's integer remainder follows the dividend.
func packedStrassenRemainder(z, b int64) int64 {
	r := z % b
	if r > b/2 {
		r -= b
	}
	if r < -b/2 {
		r += b
	}
	return r
}

func TestPackedStrassenBoundaryDecode(t *testing.T) {
	const k int64 = 1024
	for l := -k; l <= k; l++ {
		for _, h := range []int64{-k, -k + 1, -1, 0, 1, k - 1, k} {
			// If the two support counts are both k, every term is +/-1,
			// so l must have the parity of k. Otherwise |l| <= k-1.
			for _, full := range []bool{false, true} {
				if full && (k-l)%2 != 0 || !full && packedStrassenAbs(l) == k {
					continue
				}
				const b int64 = 2047
				z := l + b*h
				r := packedStrassenRemainder(z, b)
				if full && packedStrassenAbs(r) == 1023 {
					if r > 0 {
						r -= b
					} else {
						r += b
					}
				}
				if r != l || (z-r)/b != h {
					t.Fatalf("radix 2047 failed l=%d h=%d full=%t", l, h, full)
				}
			}
			// For radix 1023, W is the row support. The test is
			// monotone in W, so check the endpoints and both sides
			// of its only transition instead of all possible W.
			const b int64 = 1023
			z := l + b*h
			r := packedStrassenRemainder(z, b)
			edge := b - packedStrassenAbs(r)
			for _, w := range []int64{packedStrassenAbs(l), edge - 1, edge, k} {
				if w < packedStrassenAbs(l) || w > k {
					continue
				}
				got := r
				if packedStrassenAbs(r) >= b-w {
					got = l // replace only this low digit by its source dot product
				}
				if got != l || (z-got)/b != h {
					t.Fatalf("radix 1023 failed l=%d h=%d W=%d", l, h, w)
				}
			}
		}
	}
}
