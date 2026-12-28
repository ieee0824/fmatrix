package tritfew

import (
	"bytes"
	"testing"

	"fmatrix/internal/tritone"
)

func TestChooseVersusBothPacks(t *testing.T) {
	for _, m := range []int{1, 2, 7, 8, 9, 40, 509, 4095, 4096} {
		for _, nnz := range []int{0, 3, 19, 20, 30, 31, 44, 75, 127, 128, -1} {
			a := make([]int8, 128*m)
			for i := range m {
				count := nnz
				if count < 0 {
					count = (3*i + 1) % 129
				}
				for j := range count {
					k := j
					if i&2 != 0 {
						k = (j*41 + i) & 127
					}
					a[128*i+k] = int8(2*((i+j)%2) - 1)
				}
			}
			p, err := PackOptimal(a, m)
			if err != nil {
				t.Fatal(err)
			}
			r, s := p.Cost()
			q, err := tritone.Pack(a, m)
			if err != nil {
				t.Fatal(err)
			}
			one := 876 + 166*m
			if q.Signs() {
				one = 953 + 83*m
			}
			have, err := Choose(a, m)
			if err != nil {
				t.Fatal(err)
			}
			want := r+s < one || r+s == one && p.Bytes() < q.Bytes()
			if few, ok := have.(*Plan); ok != want || ok && !bytes.Equal(few.data, p.data) {
				t.Fatal(m, nnz, one, r+s, want, have.Bytes(), p.Bytes())
			}
			alt, err := Sample(a, m)
			if err != nil {
				t.Fatal(err)
			}
			var b [128]int8
			var w [512]uint32
			for j := range b {
				b[j] = int8(j*47 - 128)
			}
			out := make([]int32, m)
			for _, z := range []Reader{have, alt} {
				if z.Bytes() != z.BackingBytes() || z.Bytes() > 32*m || z.WorkLen1() > 512 || z.Mul1(out, b[:], w[:z.WorkLen1()]) != nil {
					t.Fatal(m, nnz)
				}
				for i, got := range out {
					var v int32
					for j, x := range a[i*128 : i*128+128] {
						v += int32(x) * int32(b[j])
					}
					if v != got {
						t.Fatal(m, nnz, i, v, got)
					}
				}
			}
		}
	}
}

func TestSelectChecksUnsampledRows(t *testing.T) {
	for _, f := range []func([]int8, int) (Reader, error){Choose, Sample} {
		for _, x := range []int8{0, 1} {
			a := make([]int8, 128*32)
			for i := range a {
				a[i] = x
			}
			for _, j := range []int{0, len(a) - 1, 128 * 2} {
				a[j] = -128
				if p, e := f(a, 32); p != nil || e != ErrTrit {
					t.Fatal(j, e)
				}
				a[j] = x
			}
			if p, e := f(a, 31); p != nil || e != ErrShape {
				t.Fatal(e)
			}
		}
	}
}

// A biased set of eight strata can completely conceal the empty rows.
// Six dense records and two partials force the first feasible multiple
// of three above the one-reader threshold, 1329, not merely 1328.
func TestSampleMaximumLoss(t *testing.T) {
	const m = 4096
	a := make([]int8, m*128)
	for i := range 8 {
		j := (2*i + 1) * m / 16
		for z := range 128 {
			group := 3*(z/8) + (z%8)/3
			if i < 6 || group < 20+5*(i-6) {
				a[128*j+z] = 1
			}
		}
	}
	full, err := Choose(a, m)
	if err != nil {
		t.Fatal(err)
	}
	alt, err := Sample(a, m)
	if err != nil {
		t.Fatal(err)
	}
	chosen, ok := alt.(*tritone.Plan)
	if !ok || chosen.Signs() {
		t.Fatal("sample should select the ordinary 32-byte reader")
	}
	few, ok := full.(*Plan)
	if !ok {
		t.Fatal("need mixed rows")
	}
	r, s := few.Cost()
	if r+s != 43087 || 876+166*m != 680812 {
		t.Fatal(r, s, few.Stats())
	}
}
