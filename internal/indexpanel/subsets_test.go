//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func checkSubsetProduct(t *testing.T, p Product, cols []byte, k, d int) {
	t.Helper()
	m := len(cols) / d
	work := make([]uint32, p.WorkLen4()+2)
	out := make([]int32, 4*m+2)
	b := make([]int8, 4*k+1)[1:]
	want := make([]int32, 4*m)
	w, dst := work[1:len(work)-1], out[1:len(out)-1]
	if p.Mul4(dst[1:], b, w) != ErrShape || p.Mul4(dst, b[1:], w) != ErrShape || p.Mul4(dst, b, w[1:]) != ErrShape {
		t.Fatal("invalid bounds")
	}
	for pass := range 4 {
		clear(want)
		for i := range b {
			switch pass {
			case 0:
				b[i] = -128
			case 1:
				b[i] = 127
			case 2:
				b[i] = int8(-128 + 255*((i+i/4)&1))
			default:
				b[i] = int8(59*i + 17*i/7)
			}
		}
		for i, x := range cols {
			for lane := range 4 {
				want[4*(i/d)+lane] += int32(b[4*int(x)+lane])
			}
		}
		for i := range w {
			w[i] = 0x3333cccc
		}
		if err := p.Mul4(dst, b, w); err != nil {
			t.Fatal(err)
		}
		if work[0] != 0 || work[len(work)-1] != 0 || out[0] != 0 || out[len(out)-1] != 0 {
			t.Fatal("bounds")
		}
		if !slices.Equal(dst, want) {
			for i, x := range dst {
				if x != want[i] {
					t.Fatalf("k=%d m=%d d=%d pass=%d output[%d]=%d want %d", k, m, d, pass, i, x, want[i])
				}
			}
		}
	}
	if n := testing.AllocsPerRun(3, func() { _ = p.Mul4(dst, b, w) }); n != 0 {
		t.Fatal("allocations", n)
	}
}

func observedFixture(n, d, m int) []byte {
	rng := rand.New(rand.NewPCG(uint64(n*128+d), uint64(m)))
	cols := make([]byte, 0, d*m)
	for i := range m {
		order := rng.Perm(n)
		row := cols[len(cols) : len(cols)+d]
		for j := range d {
			x := order[j]
			if i < n {
				x = (i + j) % n
			}
			row[j] = byte(256 - n + x)
		}
		slices.Sort(row)
		cols = append(cols, row...)
	}
	return cols
}

func TestObservedSubsets(t *testing.T) {
	for n := 7; n <= 43; n++ {
		for _, d := range []int{1, min(n, 16), min(n, 32)} {
			m := 257 + n
			cols := observedFixture(n, d, m)
			raw := slices.Clone(cols)
			p, err := PackObservedSubsets(raw, m, 256, d)
			if err != nil {
				t.Fatal(err)
			}
			clear(raw)
			count, slots := p.Entries(), 0
			for j, v := range count {
				if v < 1 || v > m || v > 1<<((p.Width()+j)/3) {
					t.Fatal("count", v)
				}
				slots += v
			}
			if p.Bytes() != n+2*slots+(m*p.Width()+7)/8 || p.WorkLen4() <= 2*slots || p.Rewrites() != 0 {
				t.Fatal("footprint")
			}
			checkSubsetProduct(t, p, cols, 256, d)
		}
	}
	for _, n := range []int{32, 36, 40, 43} {
		cols := observedFixture(n, 16, 16389)
		p, err := PackObservedSubsets(cols, 16389, 256, 16)
		if err != nil {
			t.Fatal(err)
		}
		checkSubsetProduct(t, p, cols, 256, 16)
	}
}

func TestObservedReject(t *testing.T) {
	for _, n := range []int{1, 6, 44} {
		if _, err := PackObservedSubsets(observedFixture(n, 1, n), n, 256, 1); err == nil {
			t.Fatal("accepted", n)
		}
	}
	if _, err := PackObservedSubsets([]byte{0, 1, 2, 3, 4, 5, 6, 6}, 2, 128, 4); err == nil {
		t.Fatal("duplicates")
	}
	if (*SubsetTables)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
