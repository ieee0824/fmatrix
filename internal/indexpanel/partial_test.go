//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

func partialData(m, k int, seed uint64) ([]int8, []int8) {
	r := rand.New(rand.NewPCG(101, seed))
	a := make([]int8, m*k)
	b := make([]int8, k*4)
	for i := range m {
		for j := range k {
			v := int8(r.Uint32() & 1)
			switch i {
			case 0:
				v = 1
			case 1:
				v = 0
			case 2:
				v = int8(j & 1)
			case 3:
				v = int8((j + 1) & 1)
			}
			a[k*i+j] = v
		}
	}
	for j := range k {
		b[j*4] = -128
		b[j*4+1] = 127
		b[j*4+2] = int8(r.Uint32())
		b[j*4+3] = int8(j*37 - 62)
	}
	return a, b
}

func partialReference(a, b []int8, m, k int) []int32 {
	out := make([]int32, 4*m)
	for i := range m {
		for j := range k {
			for q := range 4 {
				out[i*4+q] += int32(a[i*k+j]) * int32(b[j*4+q])
			}
		}
	}
	return out
}

func partialCheck(t *testing.T, p *PartialPlan, b []int8, w []uint32, out, want []int32) {
	t.Helper()
	native := p.Mul4
	for j, run := range []func([]int32, []int8, []uint32) error{native, p.MulGo4, p.MulLegacy4} {
		if j == 2 && p.mode != PartialFull16 {
			continue
		}
		for h := range out {
			out[h] = 31415
		}
		for h := range w {
			w[h] = 0x4312ccff
		}
		if e := run(out, b, w); e != nil {
			t.Fatal(e, p.mode, p.k)
		}
		if !slices.Equal(want, out) {
			for q, x := range out {
				if x != want[q] {
					t.Fatalf("mode=%d k=%d run=%d row=%d lane=%d have=%d want=%d", p.mode, p.k, j, q/4, q%4, x, want[q])
				}
			}
		}
	}
}

func TestPartialSizes(t *testing.T) {
	for k := 1; k <= 128; k++ {
		m := 3 + k%37
		a, b := partialData(m, k, uint64(k))
		want := partialReference(a, b, m, k)
		for mde := PartialFull16; mde <= PartialFull32; mde++ {
			p, e := PackPartial(a, m, k, mde)
			if e != nil || p.Bytes() != m*((k+7)/8) || p.WorkLen4() > 8192 {
				t.Fatal(mde, k, e)
			}
			if k == 128 && p.WorkLen4()*4 != [...]int{32768, 32768, 32768, 24576, 24576, 16384, 4096}[mde] {
				t.Fatal(mde, p.WorkLen4())
			}
			w := make([]uint32, p.WorkLen4()+1)
			w[0] = 12345
			partialCheck(t, p, b, w[1:], make([]int32, len(want)), want)
			if w[0] != 12345 {
				t.Fatal("write below table")
			}
		}
	}
}

func TestPartialColumns(t *testing.T) {
	const m, k = 257, 128
	a, _ := partialData(m, k, 213)
	for j := range k {
		for h := range k {
			a[(2*j+1)*k+h] = 0
			a[(2*j+2)*k+h] = 1
		}
		a[(2*j+1)*k+j] = 1
		a[(2*j+2)*k+j] = 0
	}
	for mde := PartialFull16; mde <= PartialFull32; mde++ {
		p, e := PackPartial(a, m, k, mde)
		if e != nil {
			t.Fatal(e)
		}
		w := make([]uint32, p.WorkLen4())
		out := make([]int32, m*4)
		for base := 0; base < k; base += 4 {
			b := make([]int8, k*4)
			for q := range 4 {
				b[(base+q)*4+q] = 1
			}
			if e := p.Mul4(out, b, w); e != nil {
				t.Fatal(mde, e)
			}
			for i, v := range out {
				if v != int32(a[i/4*k+base+i%4]) {
					t.Fatal(mde, base, i, v)
				}
			}
		}
	}
}

func TestPartialAllSigns(t *testing.T) {
	if os.Getenv("FMATRIX_PARTIAL") != "full" {
		t.Skip("all sign combinations")
	}
	for mde := PartialHalf15; mde <= PartialHalf16; mde++ {
		g := partialGroups(128, mde)
		var pivot []int
		for _, q := range g.parts[:g.n] {
			if q.sign >= 0 {
				pivot = append(pivot, q.col+q.width)
			}
		}
		m := 1 << len(pivot)
		a, b := partialData(m, 128, uint64(mde))
		for i := range m {
			for lane, col := range pivot {
				a[128*i+col] = int8(i>>lane) & 1
			}
		}
		p, e := PackPartial(a, m, 128, mde)
		if e != nil {
			t.Fatal(e)
		}
		want := partialReference(a, b, m, 128)
		partialCheck(t, p, b, make([]uint32, p.WorkLen4()), make([]int32, len(want)), want)
		t.Log("layout, sign combinations", mde, m)
	}
}

func TestPartialBad(t *testing.T) {
	for _, v := range []struct {
		a    []int8
		m, k int
		kind PartialMode
	}{
		{nil, 0, 1, 0}, {nil, 1, 129, 1}, {nil, 1, 0, 0}, {nil, int(^uint(0) >> 1), 2, 3},
		{[]int8{-1}, 1, 1, 0}, {[]int8{2}, 1, 1, 1}, {[]int8{1}, 1, 1, 7},
	} {
		if _, e := PackPartial(v.a, v.m, v.k, v.kind); e != ErrShape {
			t.Fatal(v, e)
		}
	}
	p, _ := PackPartial([]int8{1}, 1, 1, PartialHalf14)
	d, b, w := make([]int32, 4), make([]int8, 4), make([]uint32, p.WorkLen4())
	if p.Mul4(d, b, nil) != ErrShape || p.MulGo4(nil, b, w) != ErrShape || p.Mul4(d, nil, w) != ErrShape || p.MulLegacy4(d, b, w) != ErrShape || (*PartialPlan)(nil).Mul4(d, b, w) != ErrShape {
		t.Fatal("invalid slice accepted")
	}
}
