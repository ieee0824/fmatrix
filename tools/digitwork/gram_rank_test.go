package digitwork

import "testing"

// H+H^T=2I and H^T H=nI. On the first half of the columns of
// C=H-I, the difference between the top and bottom halves is I.
func gramBand(n int) []int {
	if n == 1 {
		return []int{1}
	}
	m := n / 2
	sub := gramBand(m)
	h := make([]int, n*n)
	for i := range m {
		for j := range m {
			h[i*n+j] = sub[i*m+j]
			h[i*n+m+j] = sub[i*m+j]
			h[(m+i)*n+j] = -sub[j*m+i]
			h[(m+i)*n+m+j] = sub[j*m+i]
		}
	}
	return h
}

func TestGramPackedZeroFamily(t *testing.T) {
	for _, n := range []int{4, 8, 16, 32, 64, 128, 256} {
		c := gramBand(n)
		for i := range n {
			c[i*n+i]--
		}
		for i := range n / 2 {
			for j := range n / 2 {
				x, y := 0, c[i*n+j]-c[(i+n/2)*n+j]
				for k := range n {
					x -= c[k*n+i] * c[k*n+j]
				}
				delta := 0
				if i == j {
					delta = 1
				}
				if x != -(n-1)*delta || y != delta || x+(n-1)*y != 0 {
					t.Fatal(n, i, j, x, y)
				}
			}
		}
	}
	// For a two-band choice, its off-diagonal entry occurs in no
	// other selection. Count the independent rank-one features.
	for d, want := range map[int]int{2: 16384, 3: 49152, 4: 98304} {
		distinct := map[[2]int]bool{}
		for i := range d {
			for j := i + 1; j < d; j++ {
				for a := range 128 {
					for b := range 128 {
						distinct[[2]int{128*i + a, 128*j + b}] = true
					}
				}
			}
		}
		if len(distinct) != want {
			t.Fatal(d, len(distinct), want)
		}
	}
}

func TestCarryRowCountingLimit(t *testing.T) {
	// A fixed integer-weight linear check guaranteed for *all* inputs.
	const k, b, m, g = 512, 179, 4, 6
	a := (k + b/2 - 4) / (b + 1)
	low := (k + b/2 + 4) / b
	mid := (k + b/2 + 4 + low) / b
	if a != 3 || low != a || mid != a || k*(1+b+b*b) > 1<<24-512 {
		t.Fatal(a, low, mid)
	}
	// All signed differences in the collision box can actually occur.
	clip := func(x int) int { return min(k, max(-k, x)) }
	for x := -a; x <= a; x++ {
		for y := -a; y <= a; y++ {
			r, s := clip(b*x)-b*x, clip(b*y-x)-(b*y-x)
			if energyAbs(r) > b/2-4 || energyAbs(s) > b/2-4 {
				t.Fatal(r, s)
			}
			l, d, c := energyPair(clip(b*x), clip(b*y-x), b)
			if l != r || d != s || c != y {
				t.Fatal(x, y, l, d, c)
			}
		}
	}
	pow := 1
	for range g {
		pow *= m
	}
	u := (pow - 1 + b - 1) / b
	cap := (1 << 24) / k
	if u != 23 || (u+1)*(pow-1)/(m-1) > cap {
		t.Fatal(u)
	}
	images := 1 + a*(b+1)*cap
	if pow*pow > images || pow*pow*m*m <= images {
		t.Fatal(images)
	}
}
