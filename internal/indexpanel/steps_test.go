//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

// A column constant on stride-length blocks can be assigned to
// this digit if its sampled values repeat thereafter. Exhaust all
// radices and all subsets of label differences on small inputs.
func stepIndependent(x []shiftMask, r, stride int) bool {
	for set := 1; set < 1<<(r-1); set++ {
		var v shiftMask
		for i := 1; i < r; i++ {
			if set>>(i-1)&1 != 0 {
				v = shiftXor(v, shiftXor(x[i*stride], x[0]))
			}
		}
		if v == (shiftMask{}) {
			return false
		}
	}
	return true
}

func stepOracle(x []shiftMask, k, stride int) bool {
	n := len(x)
	if stride >= n {
		return true
	}
	for r := 2; r <= 1+(n-1)/stride; r++ {
		if r > k+1 || !stepIndependent(x, r, stride) {
			continue
		}
		var drop shiftMask
		valid := true
		for c := 0; c < k; c++ {
			bit := func(j int) bool { return x[j][c>>6]>>(c&63)&1 != 0 }
			d := []int{}
			for i := 0; i < r; i++ {
				if bit(i * stride) {
					d = append(d, i)
				}
			}
			if len(d) == 0 || len(d) == r {
				for j := 0; j < n; j++ {
					if bit(j) != bit(j/(stride*r)*(stride*r)) {
						valid = false
						break
					}
				}
				continue
			}
			for i := 0; i < n; i++ {
				if bit(i) != bit(i/stride%r*stride) {
					valid = false
					break
				}
			}
			drop[c>>6] |= 1 << (c & 63)
		}
		if !valid {
			continue
		}
		y := slices.Clone(x)
		for i := range y {
			for z := range 2 {
				y[i][z] &^= drop[z]
			}
		}
		if stepOracle(y, k, stride*r) {
			return true
		}
	}
	return false
}

func testStepProduct(t *testing.T, x []shiftMask, p *TranslatePlan) {
	t.Helper()
	b := make([]int8, p.k*4)
	for i := range b {
		b[i] = int8(i*131 - 128)
	}
	dst := make([]int32, 4*p.m)
	if err := p.Mul4(dst, b, nil); err != nil {
		t.Fatal(err)
	}
	for i, v := range x {
		var sum [4]int32
		for j := 0; j < p.k; j++ {
			if v[j>>6]>>(j&63)&1 != 0 {
				for lane := range 4 {
					sum[lane] += int32(b[4*j+lane])
				}
			}
		}
		if !slices.Equal(sum[:], dst[4*i:4*i+4]) {
			t.Fatal(i, v, sum, dst[4*i:4*i+4])
		}
	}
}

func checkStep(t *testing.T, x []shiftMask, k int, ok bool) {
	t.Helper()
	p, s := stepPlan(x, k)
	if s.Recognized != ok {
		t.Fatal("recognition", x, k, s, ok)
	}
	if !ok {
		return
	}
	want := checkPriceAll(x, 2)
	if want != (shiftPrice{s.Bytes, s.Adds}) || s.Bytes != s.Lower || s.Adds != s.LowerAdds ||
		p.Bytes() != want.size || p.Stats().Adds != want.adds || s.Blocks > k+1 || s.Inspected != 0 || s.Capped != 0 {
		t.Fatal(x, k, p.Stats(), s, want)
	}
	testStepProduct(t, x, p)
}

func TestStepsRecognize(t *testing.T) {
	limit := 12
	if os.Getenv("FMATRIX_STEPS") == "full" {
		limit = 17
	}
	total, hits := 0, 0
	for k := 1; k <= 4; k++ {
		for m := 1; m*k <= limit && m <= 1<<k+1; m++ {
			x := make([]shiftMask, m)
			for bits := 0; bits < 1<<(m*k); bits++ {
				for i := range x {
					x[i][0] = uint64(bits>>(i*k)) & (1<<k - 1)
				}
				ok := stepOracle(x, k, 1)
				checkStep(t, x, k, ok)
				if ok {
					hits++
				}
				total++
			}
		}
	}
	t.Log("binary matrices and exact digit plans", total, hits)
}

func TestStepsRandom(t *testing.T) {
	trials := 90
	if os.Getenv("FMATRIX_STEPS") == "full" {
		trials = 1500
	}
	r := rand.New(rand.NewPCG(1009, 1013))
	for trial := 0; trial < trials; trial++ {
		k := 1 + r.IntN(128)
		perm := r.Perm(k)
		var columns []func(int) bool
		all := 1
		for levels := 1 + r.IntN(5); levels > 0 && all < 75 && len(columns) < k; levels-- {
			stride := all
			radix := 2 + r.IntN(min(7, k-len(columns)))
			hole := r.IntN(radix)
			for i := 0; i < radix; i++ {
				if i == hole {
					continue
				}
				sign := r.IntN(2) == 1
				columns = append(columns, func(row int) bool { return (row/stride%radix == i) != sign })
			}
			for j := r.IntN(min(k-len(columns)+1, 8)); j > 0; j-- {
				s := r.Uint32()
				columns = append(columns, func(row int) bool { return s>>(row/stride%radix)&1 != 0 })
			}
			all *= radix
		}
		m := min(64, 1+r.IntN(all))
		x := make([]shiftMask, m)
		for j, c := range perm {
			fixed := r.IntN(2) == 0
			for i := range x {
				v := fixed
				if j < len(columns) {
					v = columns[j](i)
				}
				if v {
					x[i][c>>6] |= 1 << (c & 63)
				}
			}
		}
		checkStep(t, x, k, true)
		if m <= 12 {
			c := r.IntN(k)
			x[r.IntN(m)][c>>6] ^= 1 << (c & 63)
			checkStep(t, x, k, stepOracle(x, k, 1))
		}
	}
}

// Every additional digit value uses one marker but this example
// emits 256 literal records. The compact workspace has only 129 blocks.
func TestStepsBlockLimit(t *testing.T) {
	x := make([]shiftMask, 256)
	for d := range 128 {
		if d < 127 {
			x[2*d][(d+1)>>6] = 1 << ((d + 1) & 63)
		}
		x[2*d+1] = x[2*d]
		x[2*d][0] |= 1
	}
	p, s, e := PackSteps(priceMatrix(x, 128), len(x), 128, -1)
	if e != nil || !s.Recognized || s.Digits != 2 || s.Blocks != 129 || s.Bytes != 638 || s.Adds != 382 || p.Stats().Literals != 256 {
		t.Fatal(s, e)
	}
	testStepProduct(t, x, p)
}

func TestStepsCases(t *testing.T) {
	// 0,1,2,5 has just two singleton indicators, but the three
	// differences form a binary basis. Repeat with a disjoint bit.
	for m := 4; m <= 8; m++ {
		checkStep(t, []shiftMask{{0}, {1}, {2}, {5}, {8}, {9}, {10}, {13}}[:m], 4, true)
	}
	x := []shiftMask{{9}, {8}, {10}, {12}, {1}, {0}, {2}, {4}}
	for m, cost := range map[int]shiftPrice{8: {18, 10}, 7: {16, 9}} {
		p, s, e := PackSteps(priceMatrix(x[:m], 4), m, 4, -1)
		if e != nil || !s.Recognized || p.Bytes() != cost.size || p.Stats().Adds != cost.adds {
			t.Fatal(m, s, e)
		}
		testStepProduct(t, x[:m], p)
	}
	x = make([]shiftMask, 129)
	for i := range 128 {
		x[i+1][i>>6] = 1 << (i & 63)
	}
	p, s, e := PackSteps(priceMatrix(x, 128), 129, 128, 0)
	if e != nil || !s.Recognized || s.Digits != 1 || s.Blocks != 129 {
		t.Fatal(e, s)
	}
	testStepProduct(t, x, p)
	if _, _, e := PackSteps(nil, 0, 1, 0); e != ErrShape {
		t.Fatal(e)
	}
	if _, _, e := PackSteps([]int8{1}, 1, 1, -2); e != ErrShape {
		t.Fatal(e)
	}
	if _, _, e := PackSteps([]int8{2}, 1, 1, 8); e != ErrShape {
		t.Fatal(e)
	}
	full := 65535
	if os.Getenv("FMATRIX_STEPS") != "full" {
		full = 511
	}
	x = make([]shiftMask, full)
	for i := range x {
		x[i][0] = uint64(i)
	}
	p, s, e = PackSteps(priceMatrix(x, 16), full, 16, 0)
	if e != nil || !s.Recognized || s.Blocks > 17 {
		t.Fatal(s, e)
	}
	testStepProduct(t, x, p)
	x[1] = x[0]
	left := priceMatrix(x[:40], 16)
	for _, budget := range []int{-1, 0, 1, 8} {
		v, info, e := PackSteps(left, 40, 16, budget)
		u, base, err := PackPriced(left, 40, 16, 2, budget)
		if err != nil || e != nil || info.Recognized || info.ParentSearch != base || !slices.Equal(v.code, u.code) {
			t.Fatal("fallback", info, base, e, err)
		}
	}
}
