package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/arbor"
)

// Independent suffix dynamic program including every legal width and
// repetition. Decode by signed class only after choosing a plan.
func ribBrute(m []int, orig []int, key []byte, mode RibbonMode) int {
	dp := make([]int, len(m)+1)
	for i := len(m) - 1; i >= 0; i-- {
		w := m[i]
		dp[i] = dp[i+1] + 13 + 19*(w/4) + 5*(w%4)
		if mode >= RibbonRepeat && w <= 8 {
			for j := i + 1; j < len(m) && j < i+255 && key[j] == key[i]; j++ {
				dp[i] = min(dp[i], dp[j+1]+14+17*(w/4)+5*(w%4)+3*(j-i+1))
			}
		}
		if mode == RibbonPlain || mode == RibbonRepeat {
			continue
		}
		for width := 1; width <= 8; width++ {
			for j := i; j < len(m) && j < i+4; j++ {
				if mode == RibbonSingle && j != i || width < m[j] || width > orig[j] || mode != RibbonExpand && width != m[j] {
					break
				}
				n := j - i + 1
				c := 8 + n*(6+17*(width/4)+5*(width%4))
				if mode >= RibbonCross && width*n%4 == 0 {
					c = 8 + 6*n + 17*(n*width/4)
				}
				dp[i] = min(dp[i], c+dp[j+1])
			}
		}
	}
	return dp[0]
}

func checkRibbon(t *testing.T, a []int8, r *arbor.Recipe) {
	t.Helper()
	m := len(a) / 128
	b := make([]int8, 512)
	want := make([]int32, 4*m)
	key := make([]byte, m)
	orig := make([]int, m)
	for j := range b {
		b[j] = int8(j*57 + 127)
	}
	for i := range m {
		for j, x := range a[128*i : 128*i+128] {
			if (x != 0) != r.Flipped(j) {
				orig[i]++
			}
			for k := range 4 {
				want[4*i+k] += int32(x) * int32(b[4*j+k])
			}
		}
		if i > 0 {
			key[i] = key[i-1]
			if !slices.Equal(a[128*(i-1):128*i], a[128*i:128*(i+1)]) {
				key[i]++
			}
		}
	}
	p, e := PackQuads(a, m, 128, QuadsJump, r)
	if e != nil {
		t.Fatal(e)
	}
	normal, eligible := ribRead(p, false)
	lens := make([]int, m)
	if eligible {
		for i := range m {
			lens[i] = normal.width(i)
		}
	}
	hint := p.Bytes() - p.start - m
	for mode := RibbonPlain; mode <= RibbonGreedy; mode++ {
		q, e := PackRibbon(a, m, 128, mode, r, hint)
		if e != nil || q.WorkLen4() != p.WorkLen4() || q.signed != eligible {
			t.Fatal(mode, eligible, e)
		}
		if (!eligible || mode == RibbonPlain) && !bytes.Equal(q.data, p.data) {
			t.Fatal(mode, "unsigned control")
		}
		buf := make([]int32, m*4+2)
		w := make([]uint32, q.WorkLen4()+2)
		buf[0], buf[len(buf)-1] = 191, -141
		w[0], w[len(w)-1] = 193, 11
		if e = q.Mul4(buf[1:len(buf)-1], b, w[1:len(w)-1]); e != nil || !slices.Equal(want, buf[1:len(buf)-1]) ||
			buf[0] != 191 || buf[len(buf)-1] != -141 || w[0] != 193 || w[len(w)-1] != 11 {
			t.Fatal(mode, m, e)
		}
		if !eligible || mode == RibbonGreedy {
			continue
		}
		lo, hi, n, c := q.start, len(q.data), 0, 0
		for lo < hi {
			hi--
			h, nr, u := ribDecode(q.data[hi])
			offset := nr * u
			switch h {
			case ribNormal:
				c += normalCost(u)
			case ribCopy:
				hi--
				nr = int(q.data[hi])
				offset = u
				c += 14 + ribUnits(u) + 3*nr
			case ribLine:
				c += 8 + nr*(6+ribUnits(u))
			case ribAcross:
				c += 8 + nr*6 + 17*(nr*u/4)
			}
			n += nr
			if h == ribAcross {
				lo += offset
			} else {
				lines := nr
				if h == ribCopy {
					lines = 1
				}
				lo += lines * (u &^ 3)
				hi -= lines * (u & 3)
			}
		}
		if lo != hi || n != m || c != ribBrute(lens, orig, key, mode) {
			t.Fatal("dp", m, mode, n, c, ribBrute(lens, orig, key, mode))
		}
	}
}

func TestRibbon(t *testing.T) {
	var r arbor.Recipe
	for _, m := range []int{1, 2, 3, 4, 5, 31, 32, 33, 129, 254, 255, 256, 257, 509, 510, 511, 765} {
		a := make([]int8, 128*m)
		for i := range m {
			for j := range m % 9 {
				a[128*i+j] = 1
			}
		}
		checkRibbon(t, a, &r)
	}
	a := make([]int8, 129*128)
	for i := range 129 {
		for j := range i {
			a[128*i+j] = 1
		}
	}
	checkRibbon(t, a, &r)
	checkRibbon(t, a[:128*128], &r)
	for t0 := 1; t0 <= 8; t0++ {
		for n := 1; n <= 4; n++ {
			k, w := ribLine, t0
			if n*w%4 == 0 && w%4 != 0 {
				k = ribAcross
			}
			kind, count, width := ribDecode((ribStep{n: byte(n), w: byte(w), k: k}).header())
			if kind != k || count != n || width != w {
				t.Fatal("header", n, w)
			}
		}
	}
	rng := rand.New(rand.NewPCG(128, 256))
	r = arbor.Recipe{5, 0, 2: 31, 18: 0, 19: 1, 20: 2, 21: 3, 22: 128, 23: 129, 24: 4, 25: 130, 26: 5, 27: 131}
	for trial := range 180 {
		n := 1 + rng.IntN(47)
		a := make([]int8, n*128)
		for i := range n {
			if i > 0 && rng.IntN(3) == 0 {
				copy(a[i*128:], a[128*(i-1):128*i])
				continue
			}
			for j := range 13 {
				a[128*i+j] = int8(rng.IntN(2))
			}
		}
		if trial%2 == 0 {
			checkRibbon(t, a, &r)
		} else {
			checkRibbon(t, a, &arbor.Recipe{})
		}
	}
}

func TestRibbonReject(t *testing.T) {
	a := make([]int8, 128)
	r := arbor.Recipe{}
	for _, q := range []struct {
		m, k int
		mode RibbonMode
		r    *arbor.Recipe
	}{{0, 128, 0, &r}, {1, 127, 0, &r}, {1, 128, 0, nil}, {1, 128, RibbonGreedy + 1, &r}} {
		if _, e := PackRibbon(a, q.m, q.k, q.mode, q.r, 0); e != ErrShape {
			t.Fatal(q, e)
		}
	}
	a[0] = -1
	if _, e := PackRibbon(a, 1, 128, RibbonCross, &r, 0); e != ErrShape {
		t.Fatal(e)
	}
	if (*Ribbon)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
