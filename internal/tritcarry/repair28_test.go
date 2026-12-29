package tritcarry

import (
	"slices"
	"testing"
)

func TestRepairClasses(t *testing.T) {
	var classes [8]int
	var bySupport [6]int
	for _, w := range low28Words() {
		p := low28Byte(w)
		code := repairClass[byte(p)]
		if (code != 0) != low28Exception[byte(p)] {
			t.Fatal(w, p, code)
		}
		if code != 0 {
			classes[code-1]++
			support := 0
			for _, x := range w {
				if x != 0 {
					support++
				}
			}
			bySupport[support]++
		}
		v := projectLinear28(p)
		for b := int32(-128); b <= 127; b++ {
			y := recoverLinear28(int32(v[0])*b, int32(v[1])*b, int32(v[2])*b, int32(v[3])*b, int32(v[4])*b)
			if code != 0 {
				for j, u := range repairDelta[code-1] {
					y[j] = add24(y[j], b*u)
				}
			}
			for j, x := range w {
				if y[j] != int32(x)*b {
					t.Fatal(w, p, b, y, code)
				}
			}
		}
	}
	if classes != [8]int{9, 9, 7, 6, 2, 2, 1, 1} || bySupport != [6]int{0, 0, 0, 8, 19, 10} {
		t.Fatal(classes, bySupport)
	}
}

func TestRepairBudget(t *testing.T) {
	for _, m := range []int{1, 9, 10, 18, 19, 20, 39, 40, 41, 59, 120, 8190, 8192, 8193} {
		k := 128
		a := make([]int8, m*k)
		for i := 0; i < m; i += 10 {
			for col := range k {
				for parity := range 2 {
					u := col + parity*41 + i*17
					for j := range 5 {
						if h := i + 2*j + parity; h < m {
							a[h*k+col] = int8(u%3) - 1
						}
						u /= 3
					}
				}
			}
		}
		for _, overlap := range []bool{false, true} {
			if overlap && (m < 10 || m%10 < 8) {
				continue
			}
			p, err := PackColumns(a, m, k, Lookup28, overlap)
			if err != nil {
				t.Fatal(m, err)
			}
			original := slices.Clone(p.core.data)
			bad := 0
			for _, q := range original {
				if low28Exception[byte(q)] {
					bad++
				}
			}
			for _, budget := range []int{0, max(0, bad*4-1), bad * 4} {
				v, err := p.CheckRepair28(budget)
				if err != nil {
					t.Fatal(err)
				}
				count, fallback := v.Events()
				if fallback != (bad*4 > budget || p.overlap || m > 8192 || m < 10) || (!fallback && count != bad) || (fallback && count != 0) {
					t.Fatal(m, bad, budget, fallback, count)
				}
				if v.Bytes() != p.Bytes()+4*count || v.BackingBytes() != p.BackingBytes()+4*count || 4*count > budget {
					t.Fatal("size", count, budget)
				}
				for _, n := range []int{1, 2} {
					b := make([]int8, k*n)
					for j := range b {
						b[j] = int8(83*j - 128)
					}
					want := streamReference(a, b, m, k, n)
					dst := make([]int32, m*n)
					mul := func() {
						if e := v.Mul(dst, b, n); e != nil {
							panic(e)
						}
					}
					mul()
					if !slices.Equal(want, dst) || !slices.Equal(original, p.core.data) {
						t.Fatal(m, k, n, overlap, budget)
					}
					if m == 40 && testing.AllocsPerRun(2, mul) != 0 {
						t.Fatal("allocated")
					}
				}
			}
		}
	}
}

// An exact triple of errors: every -92 maps to -2 instead of +1
// in the first row. 128 of them put a provisional dot product at
// +2^23, which wraps to -2^23 before the corrections are added.
func TestRepairWrap(t *testing.T) {
	const k = MaxInner
	for _, m := range []int{10, 40} {
		a := make([]int8, m*k)
		for i := 0; i < m; i += 10 {
			for col := range k {
				a[i*k+col] = -1
				if col < 128 {
					a[i*k+col] = 1
					a[(i+4)*k+col] = -1
					a[(i+8)*k+col] = -1
				}
			}
		}
		p, err := PackColumns(a, m, k, Lookup28, false)
		if err != nil {
			t.Fatal(err)
		}
		v, err := p.CheckRepair28(4 * 128 * (m / 10))
		if err != nil {
			t.Fatal(err)
		}
		if count, lookup := v.Events(); count != 128*(m/10) || lookup {
			t.Fatal(count, lookup)
		}
		for _, n := range []int{1, 2} {
			b, dst := make([]int8, k*n), make([]int32, m*n)
			for j := range b {
				b[j] = -128
			}
			linear28Run(dst, p.core.data, b, m, k, n, true)
			if dst[0] != -(1 << 23) {
				t.Fatal("missing provisional wrap", m, n, dst[0])
			}
			want := streamReference(a, b, m, k, n)
			if err := v.Mul(dst, b, n); err != nil || !slices.Equal(want, dst) || dst[0] != 128*(k-256) {
				t.Fatal(m, n, err, dst[0], want[0])
			}
		}
	}
}

func TestRepairErrors(t *testing.T) {
	var nilPlan *WidePlan
	for _, p := range []*WidePlan{nilPlan, {}, {core: &Plan{}, code: Shift28}} {
		if _, e := p.CheckRepair28(0); e != ErrShape {
			t.Fatal(e)
		}
	}
	p, err := PackColumns(make([]int8, 1280), 10, 128, Lookup28, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := p.CheckRepair28(-1); e != ErrShape {
		t.Fatal(e)
	}
	v, err := p.CheckRepair28(0)
	if err != nil {
		t.Fatal(err)
	}
	if count, fallback := v.Events(); count != 0 || fallback {
		t.Fatal(count, fallback)
	}
	a, b := make([]int32, 10), make([]int8, 128)
	if (*Repair28)(nil).Mul(a, b, 1) != ErrShape || v.Mul(a, b, 3) != ErrShape ||
		v.Mul(a[:9], b, 1) != ErrShape || v.Mul(a, b[:127], 1) != ErrShape {
		t.Fatal("invalid shape")
	}
}
