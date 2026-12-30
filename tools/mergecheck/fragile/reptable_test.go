package main

import "testing"

// Reference counts come from a separate scalar enumeration over physical
// inputs. It checked every local dot, every thin-factor dot and every cell.
// Here both implementations also use the independent generator identity.
func TestRepTables(t *testing.T) {
	type reference struct {
		adds, neg, sx, sxy, p, q, h, correction, centerAndFinal, overlaps, residual, total uint64
	}
	want := [...]reference{
		// r=8, row-specific then pooled. Within each, original
		// and flipped, each in AB then BtAt order.
		{1219, 14, 16, 61, 0, 0, 0, 0, 0, 0, 64, 1310},
		{1612, 12, 8, 61, 0, 0, 0, 0, 0, 0, 64, 2205},
		{1204, 35, 16, 93, 38, 58, 24, 4320, 4384, 0, 64, 10052},
		{1606, 31, 24, 145, 41, 38, 28, 3148, 4440, 3584, 120, 13490},
		{1219, 14, 16, 58, 0, 0, 0, 0, 0, 0, 64, 1307},
		{1612, 12, 8, 58, 0, 0, 0, 0, 0, 0, 64, 2202},
		{1204, 35, 16, 88, 42, 45, 30, 3904, 4384, 0, 64, 9631},
		{1606, 31, 24, 138, 40, 42, 28, 3476, 4440, 3584, 120, 13811},
		// r=16, row-specific then pooled. Within each, original
		// and flipped, each in AB then BtAt order.
		{8922, 76, 16, 63, 0, 0, 0, 0, 0, 0, 256, 9077},
		{14675, 50, 8, 63, 0, 0, 0, 0, 0, 0, 256, 18892},
		{8676, 237, 16, 95, 224, 251, 123, 131655, 67712, 0, 256, 208391},
		{14278, 253, 24, 155, 222, 224, 125, 118405, 68192, 122880, 736, 328283},
		{8922, 76, 16, 63, 0, 0, 0, 0, 0, 0, 256, 9077},
		{14675, 50, 8, 63, 0, 0, 0, 0, 0, 0, 256, 18892},
		{8676, 237, 16, 95, 179, 191, 124, 100598, 67712, 0, 256, 177334},
		{14278, 253, 24, 154, 182, 179, 126, 95004, 68192, 122880, 736, 304881},
		// r=32, row-specific then pooled. Within each, original
		// and flipped, each in AB then BtAt order.
		{68566, 256, 16, 63, 0, 0, 0, 0, 0, 0, 1024, 68901},
		{124371, 216, 8, 63, 0, 0, 0, 0, 0, 0, 1024, 157426},
		{68117, 547, 16, 95, 481, 895, 240, 678658, 1057024, 0, 1024, 1804457},
		{123395, 694, 24, 159, 487, 481, 239, 363883, 1059008, 2031616, 3008, 3611547},
		{68566, 256, 16, 63, 0, 0, 0, 0, 0, 0, 1024, 68901},
		{124371, 216, 8, 63, 0, 0, 0, 0, 0, 0, 1024, 157426},
		{68117, 547, 16, 95, 328, 380, 234, 283722, 1057024, 0, 1024, 1409521},
		{123395, 694, 24, 159, 346, 328, 244, 251500, 1059008, 2031616, 3008, 3499164},
	}
	k := 0
	for size, r := range []int{8, 16, 32} {
		gcdSteps := [...]uint64{9184, 147136, 2354432}[size]
		for _, pooled := range []bool{false, true} {
			x, err := generate(r, pooled, 4723)
			if err != nil {
				t.Fatal(err)
			}
			n := x.n
			cells := uint64(n * n)
			for _, flip := range []bool{false, true} {
				b := x.b
				changed := 0
				if flip {
					b, changed = x.flip(), 2*r/x.k
				}
				var literal []int64
				if r == 8 {
					literal = dense(x.a, b, n)
				}
				for _, reverse := range []bool{false, true} {
					ref := want[k]
					k++
					for _, local := range []bool{false, true} {
						out, s, err := repTableProduct(x.a, b, n, r, local, reverse)
						if err != nil {
							t.Fatal(k, local, err)
						}
						if reverse {
							out = transpose(out, n)
						}
						if err := x.verify(out, flip); err != nil {
							t.Fatal(k, local, err)
						}
						if literal != nil {
							if err := compare("representatives", out, literal, n); err != nil {
								t.Fatal(k, local, err)
							}
						}
						if s.divisions != 2*cells || s.remainders != gcdSteps ||
							s.dots != uint64(r*n) || s.nonzeros != uint64(n+changed*(n-r)) ||
							s.offsets != uint64(changed) || s.writes != cells+s.overlaps+s.finalAdds {
							t.Fatal("classification or visits", k, local, s)
						}
						var products uint64
						if reverse {
							products = uint64(r * n)
						}
						if local {
							d := s.local
							if d.Products != products || d.Adds != ref.adds || d.Negations != ref.neg ||
								d.Edges != d.Pairs+d.Adds || d.Cancelled > d.Adds || d.Outputs != s.dots ||
								s.localBytes == 0 {
								t.Fatal("local plan", k, s)
							}
						} else {
							if s.local.Products != 0 || s.local.Negations != 0 ||
								s.local.Adds != uint64(r*n*(r-1)) || s.localBytes != 0 {
								t.Fatal("literal dots", k, s)
							}
						}
						total := ref.total
						if !local {
							total += uint64(r*n*(r-1)) - (products + ref.adds + ref.neg)
						}
						if s.sx != ref.sx || s.sxy != ref.sxy || uint64(s.p) != ref.p || uint64(s.q) != ref.q ||
							uint64(s.exceptions) != ref.h || s.correction != ref.correction ||
							s.centered+s.finalAdds != ref.centerAndFinal || s.overlaps != ref.overlaps ||
							s.residual != ref.residual || s.operations() != total ||
							s.operations() != s.local.Operations()+s.sx+s.sxy+s.centered+s.overlaps+s.correction+s.finalAdds {
							t.Fatal("representative costs", k, local, s, total)
						}
						if s.bitmapBytes != cells/8 || s.blockBytes < s.bitmapBytes+s.cacheBytes ||
							s.offsetDots != ref.p*ref.q || s.maskBytes > 2048 {
							t.Fatal("storage", k, local, s)
						}
						if flip {
							if s.finalAdds != cells || s.direct != ref.p*ref.q*uint64(2*changed-1) ||
								s.maskBytes != 8<<changed || s.correction >= s.direct ||
								s.correctionBytes < s.factorBytes+s.maskBytes+8*ref.p {
								t.Fatal("thin correction", k, local, s)
							}
						} else if s.finalAdds != 0 || s.correctionBytes != 0 || s.maskBytes != 0 {
							t.Fatal("unneeded correction", k, local, s)
						}
						t.Logf("r=%d pooled=%t flip=%t reverse=%t local=%t ops=%d writes=%d gcd=%d div=%d "+
							"bytes[block=%d correction=%d factors=%d mask=%d cache=%d local=%d seen=%d]",
							r, pooled, flip, reverse, local, s.operations(), s.writes, s.remainders, s.divisions,
							s.blockBytes, s.correctionBytes, s.factorBytes, s.maskBytes, s.cacheBytes, s.localBytes, s.bitmapBytes)
					}
				}
			}
		}
	}
	if k != len(want) {
		t.Fatal(k)
	}
}

// A physical sum becomes zero after every second residual. Counting
// additions by testing the current numerical value would miss updates.
func TestRepCancellation(t *testing.T) {
	const r, n = 8, 64
	a, b := make([]int64, n*n), make([]int64, n*n)
	for i := range n {
		for j := range n {
			a[i*n+j] = 1
			if i%2 != 0 && j%r != 0 {
				a[i*n+j] = -1
			}
			b[i*n+j] = 1 - 2*int64((i/r)%2)
		}
	}
	for _, local := range []bool{false, true} {
		y, s, err := repTableProduct(a, b, n, r, local, false)
		if err != nil || s.overlaps != (r-1)*n*n || s.writes != r*n*n || s.offsets != 0 {
			t.Fatal(err, s)
		}
		for i, z := range y {
			if z != 0 {
				t.Fatalf("cell %d got %d", i, z)
			}
		}
	}
}

// Neither primitive panel consists of signs. Ratios and local signs
// vary by row and column. The thin entries exceed the radix key range.
func TestRepNonUnit(t *testing.T) {
	const r, n = 8, 64
	a, b := make([]int64, n*n), make([]int64, n*n)
	for i := range n {
		for j := range n {
			ax, by := int64(2), int64(3)
			if j%r == 1 {
				ax = 3
			}
			if i%r == 1 {
				by = 2
			}
			a[i*n+j] = ax * int64(1+i%5)
			b[i*n+j] = by * int64(7+j%3)
			if i%2 != 0 {
				a[i*n+j] *= -1
			}
			if j%2 != 0 {
				b[i*n+j] *= -1
			}
		}
	}
	want := dense(a, b, n)
	for _, reverse := range []bool{false, true} {
		for _, local := range []bool{false, true} {
			y, s, err := repTableProduct(a, b, n, r, local, reverse)
			if err != nil || s.residual != 0 || s.offsets != r || s.local.Products != r*r ||
				s.maskBytes != 0 || s.correction != s.direct || s.writes != n*n {
				t.Fatal(reverse, local, err, s)
			}
			if reverse {
				y = transpose(y, n)
			}
			if err := compare("non-unit", y, want, n); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestRepModesAndLimits(t *testing.T) {
	a, b := repModes([][]int64{{-3, -7, -3, -7, 1, 1}, {64, 64, 64, 64, 64, 64}})
	if a[0] != -7 || b[0] != -3 || a[1] != 64 || b[1] != 64 {
		t.Fatal(a, b)
	}
	// Guard before any shift used to size the mask table. Direct
	// evaluation handles large e and corrections outside [-64,64].
	var u, v [][]int64
	for range 32 {
		u = append(u, []int64{64, -64})
		v = append(v, []int64{-128, 1024})
	}
	s, out := repCounts{}, make([]int64, 4)
	repCorrect(out, 2, u, v, &s)
	if s.maskBytes != 0 || s.correction != 4*63 || s.finalAdds != 4 {
		t.Fatal(s)
	}
	if err := compare("direct fallback", out, []int64{-262144, 2097152, 262144, -2097152}, 2); err != nil {
		t.Fatal(err)
	}
	const r, n = 8, 64
	m := make([]int64, n*n)
	for i := range m {
		m[i] = 1
	}
	for _, bad := range []int64{0, -65, 65, -1 << 63} {
		m[r-1] = bad // Invalid even after the prefix GCD has reached 1.
		if _, _, err := repTableProduct(m, m, n, r, false, false); err == nil {
			t.Fatal("accepted coefficient", bad)
		}
	}
	m[r-1] = 1
	if _, _, err := repTableProduct(m[1:], m, n, r, false, false); err == nil {
		t.Fatal("accepted short input")
	}
	for i := 0; i <= r; i++ {
		m[i*n+1] = int64(i + 1)
	}
	if _, _, err := repTableProduct(m, m, n, r, false, false); err == nil {
		t.Fatal("accepted too many representatives")
	}
}
