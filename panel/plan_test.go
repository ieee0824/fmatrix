package panel

import (
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
)

func reference(a, b []int8, m, k, n int) []int32 {
	out := make([]int32, m*n)
	for i := range m {
		for c := range n {
			var sum int64
			for j := range k {
				sum += int64(a[i*k+j]) * int64(b[j*n+c])
			}
			if int64(int32(sum)) != sum {
				panic("oracle overflow")
			}
			out[i*n+c] = int32(sum)
		}
	}
	return out
}

func TestPanels(t *testing.T) {
	rng := rand.New(rand.NewPCG(90317, 19763))
	for _, dims := range [][3]int{{1, 1, 1}, {3, 1, 4}, {1, 2, 3}, {2, 3, 2}, {11, 17, 1}, {9, 16, 4}, {8, 12, 5}, {9, 65, 13}, {5, 411, 20}, {41, 33, 67}, {5, 96, 257}, {4, 8193, 7}, {3, 16385, 3}, {2, 65537, 5}, {3, MaxInner, 4}} {
		m, k, n := dims[0], dims[1], dims[2]
		a := make([]int8, m*k+1)[1:]
		b := make([]int8, k*n+1)[1:]
		for i := range a {
			switch (i / k) % 4 {
			case 0:
				a[i] = -128
			case 1:
				a[i] = int8(rng.Uint32())
			case 2:
				if rng.IntN(29) == 0 {
					a[i] = 127
				}
			}
		}
		for i := range b {
			b[i] = int8(rng.Uint32())
			if i%n == 0 {
				b[i] = -128
			}
		}
		orig := slices.Clone(a)
		right := slices.Clone(b)
		want := reference(a, b, m, k, n)
		for kind := Dense; kind <= SharedPatchBytes; kind++ {
			copy(a, orig)
			p, err := Prepare(a, m, k, kind)
			if err != nil || !slices.Equal(orig, a) {
				t.Fatal(kind, dims, err)
			}
			if kind != Dense {
				clear(a)
			}
			if p.Storage().Bytes < 0 {
				t.Fatal("storage")
			}
			s, err := p.Sizes(n)
			if err != nil || s.Table != p.TableLen() {
				t.Fatal("sizes", err)
			}
			if n == 4 && s.Right+s.Output != 0 || n != 4 && (s.Right != 4*k || s.Output != 4*m) {
				t.Fatal("temporary", s)
			}
			large := Sizes{s.Right + 1, s.Table + 1, s.Output + 1}
			work := large.Make()
			for i := range work.Table {
				work.Table[i] = 0x55aaa555
			}
			for i := range work.Right {
				work.Right[i] = -19
			}
			for i := range work.Output {
				work.Output[i] = -777
			}
			dst := make([]int32, m*n+1)
			dst[m*n] = 1234
			if err := p.Mul(dst[:m*n], b, n, work); err != nil || !slices.Equal(dst[:m*n], want) || !slices.Equal(right, b) {
				t.Fatal("bad product", dims, kind, err)
			}
			if work.Table[s.Table] != 0x55aaa555 || work.Right[s.Right] != -19 || work.Output[s.Output] != -777 || dst[m*n] != 1234 {
				t.Fatal("overrun", kind, dims)
			}
			if (k == 65 || k == 16) && testing.AllocsPerRun(5, func() {
				if p.Mul(dst[:m*n], b, n, work) != nil {
					panic("invalid")
				}
			}) != 0 {
				t.Fatal("alloc", kind)
			}
		}
	}
}

func TestZeroAndShortWorkspace(t *testing.T) {
	for kind := Dense; kind <= SharedPatchBytes; kind++ {
		for _, v := range []int8{0, 1} {
			a := make([]int8, 18)
			a[17] = v
			p, err := Prepare(a, 2, 9, kind)
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range []int{1, 4, 5, 8} {
				s, err := p.Sizes(n)
				if err != nil || s.Bytes() != int64(s.Right+4*(s.Table+s.Output)) {
					t.Fatal("sizes", err)
				}
				b := make([]int8, 9*n)
				b[len(b)-1] = -128
				dst := make([]int32, n*2)
				w := s.Make()
				want := reference(a, b, 2, 9, n)
				if err := p.Mul(dst, b, n, w); err != nil || !slices.Equal(dst, want) {
					t.Fatal(kind, n, err)
				}
				for i := range dst {
					dst[i] = 41
				}
				save := slices.Clone(dst)
				bad := func(w Workspace) {
					t.Helper()
					if p.Mul(dst, b, n, w) != ErrShape || !slices.Equal(dst, save) {
						t.Fatal("workspace", kind, n)
					}
				}
				if s.Right != 0 {
					q := w
					q.Right = q.Right[1:]
					bad(q)
				}
				if s.Output != 0 {
					q := w
					q.Output = q.Output[1:]
					bad(q)
				}
				if s.Table != 0 {
					q := w
					q.Table = q.Table[1:]
					bad(q)
				}
				if p.Mul(dst[1:], b, n, w) != ErrShape || p.Mul(dst, b[1:], n, w) != ErrShape || !slices.Equal(dst, save) {
					t.Fatal("shapes")
				}
			}
		}
	}
}

func TestInvalid(t *testing.T) {
	for _, v := range [][2]int{{0, 1}, {1, 0}, {1, 2}, {-1, 1}, {2, -5}, {math.MaxInt, 5}, {1, MaxInner + 1}} {
		if p, err := Prepare([]int8{1}, v[0], v[1], CSR); p != nil || err != ErrShape {
			t.Fatal(v)
		}
	}
	if _, err := Prepare([]int8{1}, 1, 1, 255); err != ErrShape {
		t.Fatal("kind")
	}
	p, _ := Prepare([]int8{1}, 1, 1, CSR)
	for _, n := range []int{0, -5, math.MaxInt} {
		if _, err := p.Sizes(n); err != ErrShape {
			t.Fatal(n)
		}
	}
	for _, p := range []*Plan{nil, {}} {
		if p.Mul(nil, nil, 1, Workspace{}) != ErrShape || p.Mul4(nil, nil, nil) != ErrShape || p.Storage() != (Storage{}) || p.TableLen() != 0 {
			t.Fatal("empty")
		}
	}
}

func TestConcurrent(t *testing.T) {
	a := make([]int8, 300)
	for i := range a {
		a[i] = int8(i)
	}
	for kind := Dense; kind <= SharedPatchBytes; kind++ {
		p, err := Prepare(a, 3, 100, kind)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for n := 1; n <= 8; n++ {
			wg.Go(func() {
				s, err := p.Sizes(n)
				if err != nil {
					t.Error(err)
					return
				}
				dst := make([]int32, 3*n)
				b := make([]int8, 100*n)
				for j := range b {
					b[j] = int8(j*n + 13)
				}
				if err := p.Mul(dst, b, n, s.Make()); err != nil || !slices.Equal(dst, reference(a, b, 3, 100, n)) {
					t.Error(kind, n, err)
				}
			})
		}
		wg.Wait()
	}
}
