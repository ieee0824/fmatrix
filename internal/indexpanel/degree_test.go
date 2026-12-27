//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestDegreeFiveBytes(t *testing.T) {
	rng := rand.New(rand.NewPCG(9384678, 10297))
	for _, n := range []int{16, 17, 25, 28, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 110, 256} {
		for _, m := range []int{16, 33} {
			var cols []byte
			for i := range m {
				row := make([]byte, 16)
				for j := range row {
					row[j] = byte((16*i + j) % n)
				}
				slices.Sort(row)
				cols = append(cols, row...)
			}
			dense, err := PackActiveDense(cols, m, 256, 16)
			if err != nil || dense.Bytes() != m*((n+15)&^15)+n {
				t.Fatal(err, n)
			}
			candidates := []Product{dense}
			for g := 3; g <= 5; g++ {
				p, err := PackDegree16(cols, m, 256, g)
				if n > 41 {
					if err != ErrShape {
						t.Fatal(n)
					}
					continue
				}
				size := 4
				if n > 32 {
					size = 5
				}
				if err != nil || p.Bytes() != size*m+n || p.WorkLen4() != 2*((g+(n-1)%g)<<((n-1)/g)) {
					t.Fatal(n, g, err)
				}
				candidates = append(candidates, p)
			}
			for _, p := range candidates {
				b := make([]int8, 1025)[1:]
				w := make([]uint32, p.WorkLen4()+1)[1:]
				out := make([]int32, 4*m)
				if p.Mul4(out[:len(out)-1], b, w) != ErrShape || p.Mul4(out, b[1:], w) != ErrShape || p.Mul4(out, b, w[1:]) != ErrShape {
					t.Fatal(n)
				}
				for j := range b {
					b[j] = int8(rng.Uint32())
				}
				want := make([]int32, 4*m)
				for i, x := range cols {
					for c := range 4 {
						want[4*(i/16)+c] += int32(b[4*int(x)+c])
					}
				}
				if p.Mul4(out, b, w) != nil || !slices.Equal(out, want) {
					t.Fatal(n, m)
				}
				if testing.AllocsPerRun(3, func() {
					if p.Mul4(out, b, w) != nil {
						t.Fatal(n)
					}
				}) != 0 {
					t.Fatal("allocation")
				}
			}
		}
	}
	if (*Degree5)(nil).Mul4(nil, nil, nil) != ErrShape || (&Degree5{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	for _, g := range []int{2, 6} {
		if _, err := PackDegree16(make([]byte, 16), 1, 128, g); err != ErrShape {
			t.Fatal(g)
		}
	}
	if _, err := PackActiveDense(nil, 1, 256, 0); err != ErrShape {
		t.Fatal("degree")
	}
}
