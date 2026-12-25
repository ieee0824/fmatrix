//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func shareCases(f func([]int8, []int8, int, int, []ShareRule)) {
	all := []ShareRule{ShareDirect, ShareFixed4, ShareAfter, Share64, Share256, ShareSorted, ShareTraffic, ShareOrderedTraffic, ShareBalanced, ShareA32}
	rng := rand.New(rand.NewPCG(99178, 546))
	for _, k := range []int{1, 2, 3, 4, 5, 7, 8, 16, 27, 64, 127, 129, 255, 256, 257, 259, 512, 517} {
		m := 24
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for j := range b {
			b[j] = int8(rng.Uint32())
		}
		for i := 1; i < m-1; i++ {
			for j := range k {
				switch {
				case i <= 10 && j%11 < 8:
					a[i*k+j] = int8(i - 129)
				case i <= 10 && j%11 == 9:
					a[i*k+j] = int8(rng.Uint32())
				case i > 10 && i <= 15:
					a[i*k+j] = 127
				case i > 15 && rng.IntN(5) > 1:
					a[i*k+j] = int8(rng.IntN(5) - 2)
				}
			}
		}
		f(a, b, m, k, all)
		for i := range a {
			a[i] = -128
		}
		for i := range b {
			b[i] = -128
		}
		f(a, b, m, k, all)
	}
	f(make([]int8, 128), make([]int8, 128), 4, 32, all)
	for _, k := range []int{4094, 4095, 4096, 8188, 8189, 65536} {
		a, b := make([]int8, k), make([]int8, 4*k)
		for j := range a {
			a[j] = -128
		}
		for j := range b {
			b[j] = -128
		}
		f(a, b, 1, k, []ShareRule{ShareDirect, ShareFixed4, Share256})
	}
	// 2,047 references on the same header, then 2,048 split in two.
	for _, n := range []int{2047, 2048} {
		k := 4 * n
		a, b := make([]int8, 8*k), make([]int8, 4*k)
		for i := range 8 {
			for j := range k {
				if j%4 < 2 {
					a[i*k+j] = int8(i - 128)
				}
			}
		}
		for j := range b {
			b[j] = int8(rng.Uint32())
		}
		f(a, b, 8, k, []ShareRule{ShareFixed4})
	}
}

func checkShareStream(t *testing.T, p *Share4, a []int8, rule ShareRule) {
	t.Helper()
	checkSharePriceStream(t, p, a, rule.price())
}

func checkSharePriceStream(t *testing.T, p *Share4, a []int8, price sharePrice) {
	t.Helper()
	checkShareTerms(t, p, a, func(f, n int) bool { return price.gain(f, n) > 0 })
}

func checkShareTerms(t *testing.T, p *Share4, a []int8, eligible func(int, int) bool) {
	t.Helper()
	q := &p.table
	got := make([]int8, len(a))
	uses := make([]int, len(q.size))
	offset := make([]int, len(uses)+1)
	for i, n := range q.size {
		offset[i+1] = offset[i] + int(n)
	}
	if offset[len(uses)] != len(q.positions) {
		t.Fatal("size stream")
	}
	row, raw, at := 0, 0, 0
	for _, h := range q.headers {
		visit := func(j uint16) {
			pos := row*q.k + int(j)
			if got[pos] != 0 || int8(h) == 0 {
				t.Fatal("position repeated")
			}
			got[pos] = int8(h)
		}
		n, r := int(h>>8&4095), int(h>>20&2047)
		if n > 4094 {
			t.Fatal("chunk overflow")
		}
		for _, j := range p.direct[raw : raw+n] {
			visit(j)
		}
		for _, x := range q.refs[at : at+r] {
			uses[x]++
			for _, j := range q.positions[offset[x]:offset[int(x)+1]] {
				visit(j)
			}
		}
		raw += n
		at += r
		if h&cutLast != 0 {
			row++
		}
	}
	for i, n := range q.size {
		if !eligible(uses[i], int(n)) || n > 256 {
			t.Fatal("unprofitable entry", i, n, uses[i])
		}
	}
	if !slices.Equal(a, got) || at != len(q.refs) || raw != len(p.direct) || row != q.m {
		t.Fatal("reconstruction")
	}
}

func TestSharePacking(t *testing.T) {
	shareCases(func(a, b []int8, m, k int, rules []ShareRule) {
		want := jointReference(a, b, m, k)
		price := make(map[ShareRule]int)
		for _, rule := range rules {
			p := TryShare4(a, m, k, rule)
			if p == nil {
				t.Fatal("valid operands", m, k, rule)
			}
			checkShareStream(t, p, a, rule)
			w := make([]uint32, p.WorkLen4()+1)
			y := make([]int32, len(want)+1)
			for j := range w {
				w[j] = 0xdeafbeef
			}
			for j := range want {
				y[j] = ^want[j]
			}
			if p.MulGo4(y[:4*m], b, w[:len(w)-1]) != nil || y[4*m] != 0 || !slices.Equal(y[:4*m], want) ||
				w[len(w)-1] != 0xdeafbeef {
				t.Fatal("product", k, rule)
			}
			if p.MulGo4(y, b, w) != ErrShape || p.MulGo4(y[:4*m], b[1:], w) != ErrShape ||
				(len(w) > 1 && p.MulGo4(y[:4*m], b, w[:len(w)-2]) != ErrShape) {
				t.Fatal("shape")
			}
			price[rule] = p.Bytes() + 4*p.WorkLen4()
			if m == 8 && (len(p.table.refs) != 8*k/4 || len(p.direct) != 0 ||
				len(p.table.headers) != 8*((k/2+4093)/4094)) {
				t.Fatal("header split")
			}
		}
		if len(price) >= 8 && (price[Share256] > min(price[Share64], price[ShareAfter]) ||
			price[Share64] > price[ShareFixed4] || price[ShareFixed4] > price[ShareDirect] ||
			price[ShareSorted] > price[ShareDirect]) {
			t.Fatal("dominance", k, price)
		}
	})
	if (*Share4)(nil).MulGo4(nil, nil, nil) != ErrShape || TryShare4(nil, 1, 0, Share256) != nil ||
		TryShare4([]int8{1}, 1, 1, ShareGuarded+1) != nil {
		t.Fatal("invalid plan")
	}
}

func TestShareReoptimize(t *testing.T) {
	a := make([]int8, 32)
	for i, row := range []string{"0110", "0111", "1110", "1111"} {
		for j, c := range row {
			if c == '1' {
				a[8*i+j] = -128
				a[8*i+j+4] = 127
			}
		}
	}
	for _, r := range []ShareRule{ShareDirect, ShareAfter, Share256} {
		p := TryShare4(a, 8, 4, r)
		want := 80
		if r == Share256 {
			want = 78
		}
		if p.Bytes()+4*p.WorkLen4() != want {
			t.Fatal("repartition", r, p.Bytes(), p.WorkLen4())
		}
	}
}
