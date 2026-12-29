package tritcarry

import (
	"slices"
	"testing"
)

func TestDelayed28Alphabet(t *testing.T) {
	var positions [5]int
	var support [6][2]int
	for _, w := range low28Words() {
		p := low28Byte(w)
		v := projectLinear28(p)
		y := recoverLinear28(int32(v[0]), int32(v[1]), int32(v[2]), int32(v[3]), int32(v[4]))
		bad := 0
		for j, z := range y {
			if z < -2 || z > 2 {
				t.Fatal(w, y)
			}
			if z == 2 || z == -2 {
				bad++
				positions[j]++
			}
		}
		class := repairClass[byte(p)]
		if (class == 0 && bad != 0) || (class != 0 && bad != 1) {
			t.Fatal(w, p, y)
		}
		if class == 0 {
			continue
		}
		nnz := 0
		for _, x := range w {
			if x != 0 {
				nnz++
			}
		}
		support[nnz][(class-1)>>2]++
		for parity := range 2 {
			events := []uint32{uint32(parity<<3) | uint32(class-1)}
			for i := -128; i < 128; i++ {
				b := [2]int8{int8(i), int8(-i - 1)}
				var a, c [20]int32
				fullEvents1(a[:], b[:1], events)
				pairEvents1(c[:], b[:1], events)
				if c != a {
					t.Fatal(p, parity, i, a, c)
				}
				fullEvents2(a[:], b[:], events)
				pairEvents2(c[:], b[:], events)
				if c != a {
					t.Fatal(p, parity, i, a, c)
				}
			}
		}
	}
	if support != [6][2]int{3: {8, 0}, 4: {17, 2}, 5: {6, 4}} {
		t.Fatal(support)
	}
	if positions != [5]int{15, 22, 0, 0, 0} {
		t.Fatal(positions)
	}
}

func checkDelayed28(t *testing.T, p *WidePlan, cap int, a []int8) {
	t.Helper()
	v, err := p.ScanRepair28(cap)
	if err != nil {
		t.Fatal(err)
	}
	m, k := p.core.m, p.core.k
	for _, n := range []int{1, 2} {
		b := make([]int8, k*n)
		for i := range b {
			b[i] = int8(i*29 - 128)
		}
		want := streamReference(a, b, m, k, n)
		dst := make([]int32, len(want))
		for _, op := range []func([]int32, []int8, int) error{v.MulDelayed, v.MulPair} {
			for i := range dst {
				dst[i] = -123456789
			}
			if err := op(dst, b, n); err != nil || !slices.Equal(dst, want) {
				t.Fatal(m, k, n, cap, err)
			}
			if op(dst[1:], b, n) != ErrShape || op(dst, b[1:], n) != ErrShape || op(dst, b, 3) != ErrShape {
				t.Fatal("argument validation")
			}
			if m == 40 && testing.AllocsPerRun(4, func() {
				if op(dst, b, n) != nil {
					panic("product")
				}
			}) != 0 {
				t.Fatal("allocated")
			}
		}
	}
}

func TestDelayed28Plans(t *testing.T) {
	const k = 384
	trits := low28Words()
	for _, m := range []int{1, 8, 9, 10, 19, 20, 40, 41, 79, 129, 240} {
		a := make([]int8, m*k)
		for i := range m {
			for j := range k {
				a[i*k+j] = trits[(j+17*(i/10)+i%2)%243][i%10/2]
			}
		}
		for _, dup := range []bool{false, true} {
			p, err := PackColumns(a, m, k, Lookup28, dup)
			if err != nil {
				t.Fatal(err)
			}
			for _, budget := range []int{0, m * k} {
				checkDelayed28(t, p, budget, a)
			}
		}
	}
	for _, p := range []*Repair28{nil, {}} {
		if p.MulPair(nil, nil, 1) != ErrShape || p.MulDelayed(nil, nil, 1) != ErrShape {
			t.Fatal("nil plan")
		}
	}
}

// Each word of rank -92 or +33 gives -2 in one of the first two
// provisional rows. All the other columns give -1 in that row.
func TestDelayed28Tight(t *testing.T) {
	for _, k := range []int{32768, MaxInner} {
		for _, num := range []int{65535 - k, 65536 - k} {
			const m = 20
			a := make([]int8, m*k)
			for h := range 2 {
				for side := range 2 {
					base := 10*h + side
					word := [5]int8{1, 0, -1, 0, -1}
					if h == 1 {
						word = [5]int8{-1, 1, 1, 1, 0}
					}
					for c := range k {
						if c >= num {
							a[(base+2*h)*k+c] = -1
							continue
						}
						for j, x := range word {
							a[(base+2*j)*k+c] = x
						}
					}
				}
			}
			p, err := PackColumns(a, m, k, Lookup28, false)
			if err != nil {
				t.Fatal(err)
			}
			v, err := p.ScanRepair28(16 * num)
			if err != nil || v.fallback || len(v.events) != 4*num {
				t.Fatal(k, num, err)
			}
			for _, n := range []int{1, 2} {
				dst, b := make([]int32, m*n), make([]int8, k*n)
				for j := range b {
					b[j] = -128
				}
				want := streamReference(a, b, m, k, n)
				linear28Run(dst, p.core.data, b, m, k, n, true)
				if n == 1 {
					fullEvents1(dst, b, v.events)
				} else {
					fullEvents2(dst, b, v.events)
				}
				for i := range dst {
					target := i / n
					diff := int32(0)
					if num+k == 65536 && (target < 2 || target == 12 || target == 13) {
						diff = -1 << 24
					}
					if dst[i]-want[i] != diff {
						t.Fatal(k, num, n, i, dst[i], want[i], diff)
					}
				}
				for _, op := range []func([]int32, []int8, int) error{v.MulDelayed, v.MulPair} {
					if err := op(dst, b, n); err != nil || !slices.Equal(dst, want) {
						t.Fatal(k, num, n, err)
					}
				}
			}
		}
	}
}
