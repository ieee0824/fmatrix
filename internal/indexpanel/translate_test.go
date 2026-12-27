package indexpanel

import (
	"math/bits"
	"math/rand"
	"os"
	"slices"
	"testing"
)

// Check an offered source one coordinate at a time. No signed symbols,
// suffix indexes, or candidate masks from the packer participate.
func checkShiftPrefix(x []shiftMask, t, p, step, flags, age int) int {
	length := 0
	dir, sign := 1, 1
	if flags&2 != 0 {
		dir = -1
	}
	if flags&1 != 0 {
		sign = -1
	}
	for t+length < len(x) {
		s := p + length*dir
		if s < 0 || s >= t || t+length-s > age {
			break
		}
		j := length % step
		a, b, c, d := x[t+j], x[p+j*dir], x[t+length], x[s]
		for u := 0; u < 2; u++ {
			for h := a[u] | b[u] | c[u] | d[u]; h != 0; h &= h - 1 {
				k := bits.TrailingZeros64(h)
				fst := int((a[u]>>k)&1) - sign*int((b[u]>>k)&1)
				cur := int((c[u]>>k)&1) - sign*int((d[u]>>k)&1)
				if cur != fst {
					return length
				}
			}
		}
		length++
	}
	return length
}

func checkShiftMatches(t *testing.T, x []shiftMask) {
	t.Helper()
	for _, both := range []bool{false, true} {
		for _, step := range []int{1, 2} {
			m := shiftMatches(x, step, both)
			orient := 1
			if both {
				orient = 4
			}
			for at, c := range m {
				best := 0
				for p := 0; p < at; p++ {
					for f := range orient {
						best = max(best, checkShiftPrefix(x, at, p, step, f, len(x)))
					}
				}
				if best <= step {
					best = 0
				}
				if int(c.length) != best || int(c.flags) >= orient || best > 0 && checkShiftPrefix(x, at, int(c.from), step, int(c.flags), len(x)) != best {
					t.Fatalf("step=%d both=%t rows=%v start=%d candidate=%v want=%d", step, both, x, at, c, best)
				}
			}
		}
	}
}

func checkShiftPrice(x []shiftMask, window bool) shiftPrice {
	weight := func(a shiftMask) int { return bits.OnesCount64(a[0]) + bits.OnesCount64(a[1]) }
	m := len(x)
	age := m
	if window {
		age = 64
	}
	dp := make([]shiftPrice, m+1)
	for t := m - 1; t >= 0; t-- {
		w := weight(x[t])
		dp[t] = shiftPrice{1 + w + dp[t+1].size, w + dp[t+1].adds}
		for p := max(0, t-age); p < t; p++ {
			for f := range 4 {
				c := w
				if window && f&1 == 0 {
					diff := shiftMask{x[t][0] ^ x[p][0], x[t][1] ^ x[p][1]}
					c = min(w, weight(diff))
				}
				last := checkShiftPrefix(x, t, p, 1, f, age)
				for size := 2; size <= last; size++ {
					q := dp[t+size]
					y := shiftPrice{q.size + 6 + c, q.adds + size + c}
					if y.size < dp[t].size || y.size == dp[t].size && y.adds < dp[t].adds {
						dp[t] = y
					}
				}
			}
		}
	}
	return dp[0]
}

func checkShiftOptimal(t *testing.T, x []shiftMask) {
	t.Helper()
	for _, mode := range []TranslateMode{TranslateWindow, TranslateAnchor} {
		_, cost := shiftParse(x, mode)
		if want := checkShiftPrice(x, mode == TranslateWindow); want != cost {
			t.Fatalf("mode=%d x=%v got=%v want=%v", mode, x, cost, want)
		}
	}
}

func TestShiftExhaustive(t *testing.T) {
	maxRows := 6
	if os.Getenv("FMATRIX_TRANSLATE") == "full" {
		maxRows = 8
	}
	for m := 1; m <= maxRows; m++ {
		x := make([]shiftMask, m)
		for code := 0; code < 1<<(2*m); code++ {
			for i := range x {
				x[i][0] = uint64(code>>(2*i)) & 3
			}
			checkShiftMatches(t, x)
			checkShiftOptimal(t, x)
			checkShiftAlternating(t, x)
		}
	}
}

func checkShiftResult(t *testing.T, x []shiftMask, k int) map[TranslateMode]TranslateStats {
	t.Helper()
	m := len(x)
	a := make([]int8, m*k)
	b := make([]int8, k*4)
	for i := range b {
		b[i] = int8([]int{-128, 127, -1, 0, 41, -94, 119}[i%7])
	}
	expected := make([]int32, 4*m)
	for i, row := range x {
		for j := range k {
			if row[j>>6]>>(j&63)&1 != 0 {
				a[i*k+j] = 1
				for c := range 4 {
					expected[4*i+c] += int32(b[4*j+c])
				}
			}
		}
	}
	stats := map[TranslateMode]TranslateStats{}
	plans := map[TranslateMode]int{}
	for mode := TranslateLiteral; mode <= TranslatePrefix; mode++ {
		p, e := PackTranslated(a, m, k, mode)
		if e != nil || p.WorkLen4() != 0 || p.Bytes() != cap(p.code) {
			t.Fatalf("mode=%d plan size %v", mode, e)
		}
		s := p.Stats()
		if s.Literals > s.Records || s.Records > m || s.Records-s.Literals > s.Reads/2 {
			t.Fatal(s)
		}
		stats[mode] = s
		plans[mode] = p.Bytes()
		for _, mul := range []func([]int32, []int8, []uint32) error{p.MulGo4, p.Mul4} {
			d := make([]int32, 4*m+2)
			for i := range d {
				d[i] = -999999
			}
			if err := mul(d[1:len(d)-1], b, nil); err != nil || !slices.Equal(expected, d[1:len(d)-1]) || d[0] != -999999 || d[len(d)-1] != -999999 {
				t.Fatalf("m=%d k=%d mode=%d stats=%+v err=%v", m, k, mode, s, err)
			}
		}
	}
	if plans[TranslateAnchor] > plans[TranslateLiteral] || plans[TranslateDelta] > min(plans[TranslateSigned], plans[TranslateAnchor]) ||
		plans[TranslatePair] > plans[TranslateDelta] || plans[TranslateWindow] > plans[TranslateLiteral] ||
		plans[TranslateBlend] > min(plans[TranslatePair], plans[TranslateWindow]) {
		t.Fatalf("unexpected plan size ordering %v", plans)
	}
	return stats
}

func TestShiftShapes(t *testing.T) {
	r := rand.New(rand.NewSource(20261227))
	for _, m := range []int{1, 2, 3, 4, 5, 8, 15, 31, 63, 64, 65, 66, 67, 91, 135, 257} {
		for _, k := range []int{1, 2, 15, 63, 64, 65, 96, 127, 128} {
			x := make([]shiftMask, m)
			for i := range x {
				u := shiftMask{r.Uint64(), r.Uint64()}
				if k <= 64 {
					u[0] &= 1<<k - 1
					u[1] = 0
				} else {
					u[1] &= 1<<(k-64) - 1
				}
				if i%12 >= 4 {
					u = x[3-i%4]
				}
				x[i] = u
			}
			if k == 2 || k == 128 {
				checkShiftMatches(t, x)
				checkShiftOptimal(t, x)
			}
			checkShiftResult(t, x, k)
		}
	}
}

func TestShiftBad(t *testing.T) {
	for _, bad := range []struct {
		m, k int
		a    []int8
		mode TranslateMode
	}{
		{1, 1, []int8{1}, 0}, {1, 1, []int8{0}, TranslatePrefix + 1}, {65536, 1, nil, 1}, {1, 129, nil, 2}, {0, 1, nil, 2},
		{2, 2, []int8{1}, 2}, {1, 1, []int8{-1}, 1}, {1, 1, []int8{2}, 1}, {1, -1, nil, 2},
	} {
		if p, err := PackTranslated(bad.a, bad.m, bad.k, bad.mode); p != nil || err != ErrShape {
			t.Fatalf("accepted bad input %+v", bad)
		}
	}
	p, _ := PackTranslated([]int8{1}, 1, 1, TranslateSigned)
	var nilPlan *TranslatePlan
	for _, bad := range []*TranslatePlan{p, nilPlan, {}} {
		if bad.Mul4(nil, nil, nil) != ErrShape || bad.MulGo4(nil, nil, nil) != ErrShape {
			t.Fatal("missing inputs")
		}
	}
	if p.Mul4(make([]int32, 4), make([]int8, 3), nil) != ErrShape ||
		p.MulGo4(make([]int32, 3), make([]int8, 4), nil) != ErrShape {
		t.Fatal("short buffer")
	}
}
