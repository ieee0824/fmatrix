//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkUnion(t *testing.T, cols []byte, k, d, n int) {
	t.Helper()
	m := len(cols) / d
	original := slices.Clone(cols)
	b := make([]int8, 4*k+1)[1:]
	dst := make([]int32, 4*m+2)
	want := make([]int32, 4*m)
	rng := rand.New(rand.NewPCG(uint64(n), uint64(d)))
	for groups := 2; groups <= min(5, n); groups++ {
		var p Product
		var err error
		if groups == 2 {
			p, err = PackUnionDense(cols, m, k, d)
			if err != nil || p.Bytes() != n+m*((n+15)&^15) {
				t.Fatal(n, d, "dense size", err)
			}
		} else {
			p, err = PackUnion(cols, m, k, d, groups)
			if err != nil || p.Bytes() != n+4*m {
				t.Fatal(n, d, groups, "size", err)
			}
			slots := 0
			for i := range groups {
				slots += 1 << ((i+1)*n/groups - i*n/groups)
			}
			if p.WorkLen4() != 2*slots+n {
				t.Fatal(n, groups, "workspace")
			}
		}
		if !slices.Equal(cols, original) {
			t.Fatal("changed positions")
		}
		clear(cols)
		work := make([]uint32, p.WorkLen4()+2)
		for test := range 4 {
			for i := range b {
				b[i] = [...]int8{-128, 127, int8(rng.Uint32()), int8(i * 97)}[test]
			}
			clear(want)
			for i, x := range original {
				for j := range 4 {
					want[4*(i/d)+j] += int32(b[4*int(x)+j])
				}
			}
			for i := range dst {
				dst[i] = 123456
			}
			for i := range work {
				work[i] = 0xdeadbeef
			}
			got, z := dst[1:len(dst)-1], work[1:len(work)-1]
			if err := p.Mul4(got, b, z); err != nil || !slices.Equal(got, want) {
				for i, v := range want {
					if v != got[i] {
						t.Fatalf("n=%d d=%d groups=%d test=%d pos=%d got=%d want=%d err=%v", n, d, groups, test, i, got[i], v, err)
					}
				}
				t.Fatal(err)
			}
			if work[0] != 0xdeadbeef || work[len(work)-1] != 0xdeadbeef || dst[0] != 123456 || dst[len(dst)-1] != 123456 {
				t.Fatal("overrun")
			}
			if test == 0 {
				if p.Mul4(dst, b, z) != ErrShape || p.Mul4(got, b[1:], z) != ErrShape || p.Mul4(got, b, z[1:]) != ErrShape {
					t.Fatal("accepted bad shape")
				}
				if n == 28 || n == 32 {
					if v := testing.AllocsPerRun(3, func() {
						if p.Mul4(got, b, z) != nil {
							panic("bad product")
						}
					}); v != 0 {
						t.Fatal("allocated", v)
					}
				}
			}
		}
		copy(cols, original)
	}
}

func TestUnionVariable(t *testing.T) {
	for n := 1; n <= 32; n++ {
		for _, d := range []int{1, (n + 1) / 2, n} {
			var cols []byte
			for i := 0; i < n+3; i++ {
				start := len(cols)
				for j := range d {
					cols = append(cols, byte(255-7*((i+j)%n)))
				}
				slices.Sort(cols[start:])
			}
			checkUnion(t, cols, 256, d, n)
		}
	}
}

// Exercise each possible table index for every native layout, including
// the high bit of a full 32-bit mask. Complete each support to degree 16.
func allUnionIndices(t *testing.T, n int) []byte {
	var cols []byte
	for groups := 3; groups <= 5; groups++ {
		at := 0
		for j := range groups {
			width := (n + j) / groups
			for mask := range 1 << width {
				rest := 16 - bits.OnesCount(uint(mask))
				for i := range n {
					if i >= at && i < at+width {
						if mask>>(i-at)&1 == 0 {
							continue
						}
					} else if rest > 0 {
						rest--
					} else {
						continue
					}
					cols = append(cols, byte(i*4))
				}
				if rest != 0 {
					t.Fatal("impossible degree")
				}
			}
			at += width
		}
	}
	return cols
}

func TestUnionAllTableIndices(t *testing.T) {
	for _, n := range []int{28, 32} {
		checkUnion(t, allUnionIndices(t, n), 128, 16, n)
	}
}

func TestUnionErrors(t *testing.T) {
	var u *Union
	var q *UnionDense
	for _, p := range []Product{u, q, &Union{}, &UnionDense{}} {
		if p.Mul4(nil, nil, nil) != ErrShape {
			t.Fatal("empty plan")
		}
	}
	many := make([]byte, 33)
	for i := range many {
		many[i] = byte(i)
	}
	for _, c := range [][]byte{nil, {1, 1, 2}, {1, 3, 2}, {1, 2, 64}, many} {
		m := max(1, len(c)/3)
		if _, err := PackUnion(c, m, 64, 3, 3); err != ErrShape {
			t.Fatal(c)
		}
		if _, err := PackUnionDense(c, m, 64, 3); err != ErrShape {
			t.Fatal(c)
		}
	}
	for _, g := range []int{-1, 0, 1, 2, 4, 5, 6} {
		if _, err := PackUnion([]byte{1, 2, 3}, 1, 4, 3, g); err != ErrShape {
			t.Fatal(g)
		}
	}
}
