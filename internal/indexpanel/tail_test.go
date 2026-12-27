//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// All paths, all split positions, no bridge decomposition, no bounds.
// For very short columns even the bit pattern and base are exhaustive.
func literalTail(x []int8, m, k, price int) axisChoice { return literalWithWork(x, m, k, price, 8) }

func literalWithWork(x []int8, m, k, price, unit int) axisChoice {
	type pair struct{ step, width int }
	cache := map[pair][]radixBill{}
	fees := func(u, r int) []radixBill {
		key := pair{u, r}
		if z := cache[key]; z != nil {
			return z
		}
		z := make([]radixBill, k)
		for j := range k {
			if m <= 10 {
				z[j] = radixInfinity
				for mask := 0; mask < 1<<r; mask++ {
					a := bits.OnesCount(uint(mask))
					e := 0
					for i := range m {
						if (mask>>((i/u)%r))&1 != int(x[i*k+j]) {
							e++
						}
					}
					for _, h := range []int{a, r + 1 - a} {
						b := radixBill{e*price + h, e}
						if b.less(z[j]) {
							z[j] = b
						}
					}
				}
			} else {
				tally := make([][2]int, r)
				for i := range m {
					tally[(i/u)%r][x[i*k+j]]++
				}
				var e, o, w int
				for _, v := range tally {
					if v[0] < v[1] {
						o++
					}
					if v[1] < v[0] {
						w++
					}
					e += min(v[0], v[1])
				}
				z[j] = radixBill{price*e + min(o, w+1), e}
			}
		}
		cache[key] = z
		return z
	}
	var splits [16]int
	best := axisChoice{score: 1 << 28}
	var visit func(int, int, int, []radixBill)
	visit = func(u, head, depth int, prev []radixBill) {
		n := (m + u - 1) / u
		for r := 2; r <= n; r++ {
			if u == 1 && r == n {
				continue
			}
			h := head + 2 + r
			z := slices.Clone(fees(u, r))
			for j, b := range prev {
				if b.less(z[j]) {
					z[j] = b
				}
			}
			if r < n {
				splits[depth] = u * r
				visit(u*r, h, depth+1, z)
				continue
			}
			e := 0
			for _, b := range z {
				h += b.units
				e += b.errors
			}
			area, cut := 1<<28, 0
			for _, q := range splits[:depth] {
				n := q + (m+q-1)/q
				if n < area {
					area, cut = n, q
				}
			}
			a := axisChoice{h + unit*area, e, cut}
			if a.better(best) {
				best = a
			}
		}
	}
	visit(1, 4, 0, nil)
	return best
}

func checkTail(t *testing.T, x []int8, m, k, price int, product bool) {
	t.Helper()
	s, d, err := axisInput(x, m, k, price)
	if err != nil {
		t.Fatal(err)
	}
	want := literalTail(x, m, k, price)
	u := newTail(newRagged(s), 1<<28)
	got := u.solveTail()
	if got.axisChoice != want {
		t.Fatal("path", m, k, price, got, want)
	}
	for _, limit := range []int{want.score, want.score + 1} {
		z := newTail(u.raggedBuilder, limit).solveTail()
		if limit == want.score && z.q != 0 || limit > want.score && z.axisChoice != want {
			t.Fatal("cutoff", m, k, price, z, want, limit)
		}
	}
	if !product {
		return
	}
	for _, mode := range []RadixMode{RadixMin, RadixWork, RadixPlain, RadixGo} {
		if (mode == RadixWork) != (price == 11) {
			continue
		}
		p := &TailPlan{m: m, k: k, data: u.encodeTail(x, got, mode)}
		n, e := p.Profile()
		if n != got.n || e != got.errors || p.Bytes()+4*p.WorkLen4()+(price-3)*e != got.score {
			t.Fatal("encoding", m, k, n, e, got)
		}
		expectColumnProduct(t, p, m, k, p.data, x)
		plan, err := PackTail(x, m, k, mode)
		limit := (m + 2048) * ((k + 7) / 8)
		if d >= 0 {
			limit = d * m
		}
		if err != nil || plan.Encoded() != (want.score < limit) {
			t.Fatal("fallback", m, k, err)
		}
		expectColumnProduct(t, plan, m, k, plan.data, x)
	}
}

func TestTailExhaustive(t *testing.T) {
	cases := 0
	for m := 3; m <= 10; m++ {
		x := make([]int8, m)
		for mask := 0; mask < 1<<m; mask++ {
			for i := range x {
				x[i] = int8(mask >> i & 1)
			}
			for _, c := range []int{3, 11} {
				checkTail(t, x, m, 1, c, false)
				cases++
			}
		}
	}
	t.Log("exhaustive bit columns at both prices", cases)
}

func TestTailRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261227, 1801))
	for i := range 144 {
		m := 3 + i%72
		k := 1 + rng.IntN(19)
		if i%13 == 0 {
			k = 128
		}
		x := make([]int8, m*k)
		for h := range x {
			switch i % 6 {
			case 0:
				x[h] = int8((h / k / (1 + h%k%3)) % 2)
			case 1:
				if rng.IntN(13) == 0 {
					x[h] = 1
				}
			case 2:
				if rng.IntN(5) != 1 {
					x[h] = 1
				}
			case 3:
				if h%k%3 == h/k%3 {
					x[h] = 1
				}
			default:
				x[h] = int8(rng.IntN(2))
			}
		}
		for _, p := range []int{3, 11} {
			checkTail(t, x, m, k, p, true)
		}
	}
}

func TestTailBorder(t *testing.T) {
	for _, m := range []int{22, 257, 65535} {
		k, q, score := 128, 256, 4278
		if m == 22 {
			k, q, score = 32, 11, 157
		}
		if m == 257 {
			k, q, score = 16, 16, 309
		}
		x := make([]int8, m*k)
		for i := range m {
			if m == 22 && i%11 == 0 || m == 257 && i == 256 || m == 65535 && i%2 == 1 {
				for j := range k {
					x[i*k+j] = 1
				}
			}
		}
		for _, mode := range []RadixMode{RadixMin, RadixWork} {
			p, e := PackTail(x, m, k, mode)
			if e != nil {
				t.Fatal(e)
			}
			n, fix := p.Profile()
			if p.Span() != q || fix != 0 || p.Bytes()+4*p.WorkLen4() != score {
				t.Fatal("boundary", m, n, fix, p.Span(), p.Bytes(), 4*p.WorkLen4())
			}
			expectColumnProduct(t, p, m, k, p.data, x)
			d := p.data[4+int(p.data[3]):]
			var widths []int
			prod := 1
			for range n {
				r := int(d[0]) + 256*int(d[1])
				widths = append(widths, r)
				prod *= r
				d = d[2:]
				for range r {
					d = d[1+int(d[0]):]
				}
			}
			if m == 257 && !slices.Equal(widths, []int{4, 4, 4, 5}) || m == 65535 && prod != 65536 {
				t.Fatal(m, widths)
			}
			t.Log(m, mode, widths, q, score)
		}
	}
}

func TestTailSixteen(t *testing.T) {
	const m, k = 65535, 32
	x := make([]int8, m*k)
	for i := range x {
		x[i] = int8((i / k) >> (i % 16) & 1)
	}
	s, _, _ := axisInput(x, m, k, 3)
	u := newTail(newRagged(s), 1<<28)
	// Exact lower digits and a last stripe of 255 entries. Every bit
	// column has to be assigned even when the nominal product is 65536.
	c := tailChoice{axisChoice: axisChoice{4 + 4096 + 64 + 32, 0, 256}, n: 16}
	for i := range c.widths {
		c.widths[i] = 2
	}
	p := &TailPlan{m: m, k: k, data: u.encodeTail(x, c, RadixMin)}
	expectColumnProduct(t, p, m, k, p.data, x)
	if got := u.solveTail(); got.axisChoice != c.axisChoice || got.n != 16 {
		t.Fatal(got)
	}
}

func TestTailShape(t *testing.T) {
	var bad *TailPlan
	if bad.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for _, m := range []int{1, 2, 3, 239} {
		x := make([]int8, m)
		p, e := PackTail(x, m, 1, RadixMin)
		if e != nil || p.Encoded() {
			t.Fatal(m, e)
		}
		expectColumnProduct(t, p, m, 1, nil, x)
	}
	if _, e := PackTail([]int8{2}, 1, 1, RadixMin); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := PackTail(nil, 65536, 1, RadixMin); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := PackTail([]int8{0}, 1, 1, RadixMode(5)); e != ErrShape {
		t.Fatal(e)
	}
}
