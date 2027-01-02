package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Independent enumeration of the signed base-three carry sums.
// Record all possible nonzero check contributions from each half,
// then seek an exact cancellation by a given integer spacing.
func TestWeaveSpacing(t *testing.T) {
	digits := func(n int) []int {
		a := map[int]bool{0: true}
		for range n {
			b := map[int]bool{}
			for x := range a {
				for r := -2; r <= 2; r++ {
					b[3*x+r] = true
				}
			}
			a = b
		}
		var out []int
		for x := range a {
			out = append(out, x)
		}
		return out
	}
	small, big := digits(3), digits(5)
	if len(small) != 53 || len(big) != 485 {
		t.Fatal("carry masses")
	}
	for c := 243; c <= 485; c++ {
		limit := 26 * (c + 1)
		left, right := make([]bool, limit+1), make([]bool, limit+1)
		for _, x := range small {
			for _, y := range small {
				z := c*x - y
				if z > 0 {
					left[z] = true
				}
				if z == 0 && (x != 0 || y != 0) {
					t.Fatal("small collision")
				}
			}
		}
		for _, x := range big {
			for _, y := range big {
				z := c*x - y
				if z > 0 && z <= limit {
					right[z] = true
				}
				if z == 0 && (x != 0 || y != 0) {
					t.Fatal("large collision")
				}
			}
		}
		for w := 1; w <= 900; w++ {
			clash := false
			for n := 1; n*w <= limit; n++ {
				if left[n*w] && right[n] {
					clash = true
					break
				}
			}
			if weSeparated(c, w) == clash {
				t.Fatal(c, w, clash)
			}
		}
	}
	largest := 0
	for k := 1; k <= 1152; k++ {
		v := weRule(k, true)
		lo, mid := v.limits()
		w := v.weights[3]
		if min(lo, mid) < k || !weSeparated(v.c, w) {
			t.Fatal(k, v, lo, mid)
		}
		// A nonfinite running difference is an alert. There is no
		// requirement that every possible provisional sum fit.
		if 1+v.b+v.b*v.c >= 1<<24 || 13+121*w >= 1<<24 {
			t.Fatal("scaled input")
		}
		for i := 729; i < w; i++ {
			if weSeparated(v.c, i) {
				t.Fatal("not minimal", k, w)
			}
		}
		largest = max(largest, w)
	}
	if largest != 860 {
		t.Fatal("spacing cap", largest)
	}
	v := weRule(1152, false)
	lo, mid := v.limits()
	if lo != 857 || mid != 874 || !v.valid() || !weSeparated(v.c, v.weights[3]) {
		t.Fatal(v, lo, mid)
	}
}

// A zero checksum from the old spacing is a real wrong answer if
// the middle base is changed to 462 without changing the check.
// Even the sum of absolute per-term contributions stays finite.
func TestWeaveFormerSpacingCollision(t *testing.T) {
	const k = 1152
	v := weRule(k, true)
	if v.b != 462 || v.c != 462 || v.weights[3] != 761 || weSeparated(462, 729) {
		t.Fatal(v)
	}
	a := [8]int{0, -1, -2, 1, 2}
	d := [8]int{2, 0, 1}
	old := weRule(k, false)
	var sum, abs [10]int
	trit := func(i, n int) int {
		if i < n {
			return 1
		}
		if i < -n {
			return -1
		}
		return 0
	}
	for l := range k {
		var row [10]int
		for i := range 8 {
			x := trit(l, v.b*a[i])
			w := trit(l, v.c*d[i]-a[i])
			y := trit(l, -d[i])
			row[i] = x + v.b*(w+v.c*y)
			row[8] += old.weights[i] * w
			row[9] += v.weights[i] * w
		}
		for i, x := range row {
			sum[i] += x
			abs[i] += max(x, -x)
		}
	}
	for i := range sum {
		if abs[i] >= 1<<24 || i < 9 && sum[i] != 0 {
			t.Fatal(i, sum, abs)
		}
	}
	if sum[9] != -224 {
		t.Fatal(sum)
	}
}

func TestWeaveByteMaps(t *testing.T) {
	for _, q := range []int{10, 20, 80, 130} {
		for f := weSeven; f <= wePlanes; f++ {
			counts := make([]int, f.stride(q))
			used := make([]bool, 5*len(counts))
			for i := range q {
				for pos := range 8 {
					for d := range 3 {
						x := f.address(q, i, pos, d)
						j := 5*x.at + x.digit
						if x.digit < 0 || x.digit >= 5 || used[j] {
							t.Fatal(f, q, x)
						}
						used[j] = true
						counts[x.at]++
					}
				}
			}
			if len(counts) != [5]int{24 * q / 5, 5 * q, 5 * q, 11 * q / 2, 24 * q / 5}[f] {
				t.Fatal("stride")
			}
			for _, x := range counts {
				if x < 4 || x > 5 {
					t.Fatal("occupancy", f, x)
				}
			}
		}
	}
}

func checkWeProjection(t *testing.T, tab *weTables, q int, f weKind, src []byte) {
	t.Helper()
	dst := make([]float32, 9*q+2)
	dst[0], dst[len(dst)-1] = 111, -222
	tab.row(dst[1:len(dst)-1], src, q, f)
	if dst[0] != 111 || dst[len(dst)-1] != -222 {
		t.Fatal("projection boundary")
	}
	v := tab.rule
	get := func(i, pos, d int) int {
		x := f.address(q, i, pos, d)
		return int(tritTable[src[x.at]][x.digit])
	}
	for lane := range q {
		sum := 0
		for pos := range 8 {
			x, w, y := get(lane, pos, 0), get(lane, pos, 1), get(lane, pos, 2)
			sum += v.weights[pos] * w
			want := scaledUnit * float32(x+v.b*(w+v.c*y))
			if got := dst[1+pos*q+lane]; got != want {
				t.Fatal(f, lane, pos, got, want)
			}
		}
		if dst[1+8*q+lane] != scaledUnit*float32(sum) {
			t.Fatal(f, lane, "check")
		}
	}
}

func TestWeaveTables(t *testing.T) {
	var tab weTables
	rng := rand.New(rand.NewPCG(609, 1609))
	for _, k := range []int{0, 800, 896, 1024, 1112, 1152} {
		tab.init(weRule(max(k, 1), k != 0))
		for f := weSeven; f <= wePlanes; f++ {
			const q = 10
			src := make([]byte, f.stride(q))
			// Force every byte in every position. Different affine
			// offsets prevent accidentally accepting a crossed lane.
			for i := range 243 {
				for j := range src {
					src[j] = byte((i + 23*j) % 243)
				}
				checkWeProjection(t, &tab, q, f, src)
			}
			in := make([]int8, 24*q)
			for j := range in {
				in[j] = int8(rng.IntN(3) - 1)
			}
			f.store(src, in, q)
			for j, x := range in {
				a := f.address(q, j%q, j/q%8, j/(8*q))
				if got := tritTable[src[a.at]][a.digit]; got != float32(x) {
					t.Fatal(f, j, x, got)
				}
			}
			checkWeProjection(t, &tab, q, f, src)
		}
	}
}

func TestWeaveRepair(t *testing.T) {
	const q = 10
	v := weRule(1152, false)
	for _, k := range []int{1, 7, 347, 1024, 1152} {
		r := drawReProduct(rectCase{"direct", 3, k, 24 * q, 28609})
		// Every retry is checked against independent integer answers.
		p := r.wePlan()
		for j, want := range r.want {
			for f := weSeven; f <= wePlanes; f++ {
				for row := range r.m {
					a := want[row*r.n:][:r.n]
					src, dst := make([]float32, 9*q), make([]float32, 24*q)
					for i := range 8 * q {
						lane, pos := i%q, i/q
						x, w, y := f.direct(p.left, row*k, k, p.right[f][j], q, lane, pos)
						if int(a[i]) != x || int(a[8*q+i]) != w || int(a[16*q+i]) != y {
							t.Fatal(f, i)
						}
						src[i] = scaledUnit * float32(x+v.b*(w+v.c*y))
						src[8*q+lane] += scaledUnit * float32(w*v.weights[pos])
						dst[i], dst[8*q+i], dst[16*q+i] = float32(x), float32(w), float32(y)
					}
					var st weRetry
					for lane := range q {
						// One nonfinite primary, an unusable check and
						// a finite mismatch each take a different path.
						i := 3*q + lane
						switch lane % 3 {
						case 0:
							src[i] = float32(math.Inf(-1))
						case 1:
							src[8*q+lane] = float32(math.NaN())
						case 2:
							src[8*q+lane] += scaledUnit
						}
						dst[i] = 99999
						f.retry(&v, p.left, row*k, k, p.right[f][j], q, lane, src, dst, &st)
					}
					if st.alerts != 10 || st.main != 4 || st.check != 3 || st.lanes != 6 || st.redo != 52 {
						t.Fatal(k, f, st)
					}
					for i, x := range a {
						if dst[i] != float32(x) {
							t.Fatal("repair", i, x, dst[i])
						}
					}
				}
			}
		}
	}
}
