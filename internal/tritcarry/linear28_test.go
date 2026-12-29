package tritcarry

import (
	"slices"
	"testing"
)

func low28Words() [243][5]int8 {
	var words [243][5]int8
	for i := range words {
		v := i
		for j := range words[i] {
			words[i][j] = int8(v%3) - 1
			v /= 3
		}
	}
	return words
}

func low28Byte(t [5]int8) int8 {
	return t[0] - 3*t[1] + 9*t[2] + 28*t[3] + 84*t[4]
}

func TestLinear28Alphabet(t *testing.T) {
	words := low28Words()
	var used [256]bool
	good := 0
	for _, w := range words {
		p := low28Byte(w)
		if used[byte(p)] {
			t.Fatal("duplicate byte", p)
		}
		used[byte(p)] = true
		v := projectLinear28(p)
		exact := true
		for i, b := range [...]int{1, 3, 9, 27, 82} {
			y := 0
			for j, c := range [...]int{1, -3, 9, 28, 84} {
				y += int(w[j]) * int(int8(b*c))
			}
			if int(v[i]) != y {
				exact = false
			}
		}
		if exact == low28Exception[byte(p)] {
			t.Fatal(w, p, exact)
		}
		if !exact {
			continue
		}
		good++
		for b := int32(-128); b <= 127; b++ {
			y := recoverLinear28(int32(v[0])*b, int32(v[1])*b, int32(v[2])*b, int32(v[3])*b, int32(v[4])*b)
			for j, x := range w {
				if y[j] != b*int32(x) {
					t.Fatal(w, p, b, y)
				}
			}
		}
	}
	if good != 206 {
		t.Fatal(good)
	}
}

// If 206 or more labels agree, the slopes on surviving three-point
// lines determine each row, and any surviving antipodal pair forces
// the intercept to zero. Check all multipliers, including both signs.
func TestLinear28Limit(t *testing.T) {
	type choice struct {
		m    int
		miss [243]bool
	}
	var choices []choice
	words := low28Words()
	for m := -128; m < 128; m++ {
		if m == 0 {
			continue
		}
		c := choice{m: m}
		n := 0
		for i, w := range words {
			y := 0
			for j, k := range [...]int{1, -3, 9, 28, 84} {
				y += int(w[j]) * int(int8(k*m))
			}
			if y < -128 || y > 127 {
				c.miss[i] = true
				n++
			}
		}
		if n <= 37 {
			choices = append(choices, c)
		}
	}
	if len(choices) != 12 {
		t.Fatal(len(choices))
	}
	best := 0
	var mult [5]int
	tries := 0
	var search func(int, int, [243]bool)
	search = func(start, d int, bad [243]bool) {
		if d == 5 {
			tries++
			hits := 0
			for _, x := range bad {
				if !x {
					hits++
				}
			}
			best = max(best, hits)
			return
		}
		for i := start; i <= len(choices)-(5-d); i++ {
			c := choices[i]
			if slices.Contains(mult[:d], -c.m) {
				continue
			}
			mult[d] = c.m
			next := bad
			for j, v := range c.miss {
				next[j] = next[j] || v
			}
			search(i+1, d+1, next)
		}
	}
	search(0, 0, [243]bool{})
	if tries != 192 || best != 206 {
		t.Fatal(tries, best)
	}
}

func linear28Input(m, k int, bad func(int) bool) []int8 {
	a := make([]int8, m*k)
	var easy, hard [][5]int8
	for _, t := range low28Words() {
		if low28Exception[byte(low28Byte(t))] {
			hard = append(hard, t)
		} else {
			easy = append(easy, t)
		}
	}
	for i := 0; i < m; i += 10 {
		for p := range k {
			for u := range 2 {
				x := easy[(i*79+u*37+p*3)%len(easy)]
				if bad(i/10) && (p == k-1 || p%31 == 5) && u == 1 {
					x = hard[(i*3+p)%len(hard)]
				}
				for j, c := range x {
					if r := i + 2*j + u; r < m {
						a[r*k+p] = c
					}
				}
			}
		}
	}
	return a
}

func checkLinear28(t *testing.T, m, k int, overlap bool, bad func(int) bool) {
	t.Helper()
	a := linear28Input(m, k, bad)
	p, err := PackColumns(a, m, k, Lookup28, overlap)
	if err != nil {
		t.Fatal(m, k, err)
	}
	data := slices.Clone(p.core.data)
	v, err := p.CheckLinear28()
	if err != nil {
		t.Fatal(err)
	}
	f, g := v.Blocks()
	wantFast := 0
	for i := 0; i < m/10; i++ {
		if v.eligible(i) == bad(i) {
			t.Fatal("eligibility", i)
		}
		if !bad(i) {
			wantFast++
		}
	}
	if p.overlap && linear28OK(data[2*k*(m/10):]) {
		wantFast++
	}
	if g != len(data)/(2*k) || f != wantFast {
		t.Fatal("groups", m, k, f, g, wantFast)
	}
	extra := 0
	if f > 0 && f < g {
		extra = (g + 7) / 8
	}
	if v.Bytes() != p.Bytes()+extra || v.BackingBytes() != p.BackingBytes()+extra {
		t.Fatal("metadata", v.Bytes(), p.Bytes(), extra)
	}
	for _, n := range []int{1, 2} {
		b := make([]int8, k*n)
		for j := range b {
			b[j] = int8(j*73 + j/7)
			if j%37 == 0 {
				b[j] = -128
			} else if j%13 == 0 {
				b[j] = 127
			}
		}
		before := slices.Clone(b)
		got := make([]int32, m*n)
		want := streamReference(a, b, m, k, n)
		for i := range got {
			got[i] = 999
		}
		run := func() {
			if err := v.Mul(got, b, n); err != nil {
				t.Fatal(err)
			}
		}
		run()
		if !slices.Equal(got, want) || !slices.Equal(b, before) || !slices.Equal(p.core.data, data) {
			t.Fatalf("m=%d k=%d n=%d fast=%d groups=%d", m, k, n, f, g)
		}
		if m == 200 && k == 128 && testing.AllocsPerRun(3, run) != 0 {
			t.Fatal("allocated in product")
		}
	}
}

func TestLinear28Runs(t *testing.T) {
	for _, m := range []int{1, 7, 10, 18, 19, 20, 30, 40, 41, 50, 60, 70, 80, 88, 91, 99, 120, 160, 200, 259} {
		for _, bad := range []func(int) bool{
			func(i int) bool { return false }, func(i int) bool { return true },
			func(i int) bool { return i%3 == 1 }, func(i int) bool { return i < 8 }, func(i int) bool { return i >= 17 },
		} {
			checkLinear28(t, m, 128, false, bad)
			if m%10 >= 8 {
				checkLinear28(t, m, 384, true, bad)
			}
		}
	}
	checkLinear28(t, 40, MaxInner, false, func(i int) bool { return false })
}

func TestLinear28Errors(t *testing.T) {
	var p *WidePlan
	for _, x := range []*WidePlan{p, {}, {core: &Plan{k: 128}, code: Half87}} {
		if _, err := x.CheckLinear28(); err != ErrShape {
			t.Fatal(err)
		}
	}
	var zero Linear28
	if zero.Mul(nil, nil, 1) != ErrShape {
		t.Fatal("empty plan")
	}
	p, _ = PackColumns(make([]int8, 1280), 10, 128, Lookup28, false)
	v, _ := p.CheckLinear28()
	dst, b := make([]int32, 10), make([]int8, 128)
	if v.Mul(dst, b, 0) != ErrShape || v.Mul(dst, b, 3) != ErrShape || v.Mul(dst[:9], b, 1) != ErrShape || v.Mul(dst, b[:127], 1) != ErrShape {
		t.Fatal("invalid shape")
	}
}

// For the pair 64/-64 the lowest signed byte is identical (0x80)
// in the final projection. Exercise both dispatch paths at maximal
// inner length and accumulation magnitude.
func TestLinear28Boundary(t *testing.T) {
	for _, p := range []int8{64, -64} {
		var w [5]int8
		for _, x := range low28Words() {
			if low28Byte(x) == p {
				w = x
			}
		}
		if low28Byte(w) != p {
			t.Fatal(p)
		}
		const k = MaxInner
		a, b := make([]int8, 10*k), make([]int8, 2*k)
		for i := range a {
			a[i] = w[(i/k)/2]
		}
		for i := 0; i < k; i++ {
			b[2*i], b[2*i+1] = -128, 127
		}
		x, err := PackColumns(a, 10, k, Lookup28, false)
		if err != nil {
			t.Fatal(err)
		}
		v, err := x.CheckLinear28()
		if err != nil || v.eligible(0) != (p == 64) {
			t.Fatal(p, err)
		}
		dst := make([]int32, 20)
		if err := v.Mul(dst, b, 2); err != nil || !slices.Equal(dst, streamReference(a, b, 10, k, 2)) {
			t.Fatal(p, err, dst)
		}
	}
}
