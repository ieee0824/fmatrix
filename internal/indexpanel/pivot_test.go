//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func checkPivot(t *testing.T, cols []byte, k, d, n int) {
	t.Helper()
	m := len(cols) / d
	rng := rand.New(rand.NewPCG(uint64(n), uint64(k)))
	anchor := int(slices.Max(cols))
	source := slices.Clone(cols)
	b := make([]int8, k*4+1)[1:]
	dst, want := make([]int32, m*4+2), make([]int32, m*4)
	for g := 3; g <= min(n/2, 5); g++ {
		for mode := Pivot8; mode <= Half6; mode++ {
			p, err := PackPivot(cols, m, k, d, g, mode)
			if err != nil || !slices.Equal(cols, source) {
				t.Fatal("pack", n, g, mode, err)
			}
			entries := 0
			for j := range g {
				width := (n + j) / g
				if j == g-1 || mode == Half6 {
					width--
				}
				entries += 1 << width
			}
			width := 6
			if mode == Pivot8 {
				width = 8
			}
			if p.WorkLen4()*4 != entries*width || p.Bytes() != 4*m+n {
				t.Fatal("footprint", n, g, mode, p.WorkLen4(), entries)
			}
			for _, word := range p.mask.words {
				if word>>(n-1) != 0 {
					t.Fatal("retained pivot bit")
				}
			}
			clear(cols)
			saved := slices.Clone(p.mask.words)
			work := make([]uint32, p.WorkLen4()+2)
			z := work[1 : len(work)-1 : len(work)-1]
			got := dst[1 : len(dst)-1 : len(dst)-1]
			for trial := 0; trial < 8; trial++ {
				for i := range b {
					switch trial {
					case 0, 1:
						b[i] = []int8{-128, 127}[trial]
					case 2, 3:
						if (i/4 == anchor) != (trial == 2) {
							b[i] = -128
						} else {
							b[i] = 127
						}
					case 4:
						b[i] = int8(i*51 + 1)
					default:
						b[i] = int8(rng.Uint32())
					}
				}
				clear(want)
				for i, x := range source {
					for j := range 4 {
						want[4*(i/d)+j] += int32(b[4*int(x)+j])
					}
				}
				for i := range dst {
					dst[i] = 1000000
				}
				for i := range work {
					work[i] = rng.Uint32()
				}
				lo, hi := work[0], work[len(work)-1]
				if err := p.Mul4(got, b, z); err != nil {
					t.Fatal(err)
				}
				if work[0] != lo || work[len(work)-1] != hi || dst[0] != 1000000 || dst[len(dst)-1] != 1000000 || !slices.Equal(p.mask.words, saved) {
					t.Fatal("mutated plan or guard")
				}
				if !slices.Equal(want, got) {
					for i, x := range want {
						if got[i] != x {
							t.Fatalf("n=%d k=%d d=%d g=%d mode=%d trial=%d i=%d got=%d want=%d", n, k, d, g, mode, trial, i, got[i], x)
						}
					}
				}
			}
			if p.Mul4(got[1:], b, z) != ErrShape || p.Mul4(got, b[:len(b)-1], z) != ErrShape || p.Mul4(got, b, z[1:]) != ErrShape {
				t.Fatal("bad shape")
			}
			if d == 16 && (n == 28 || n == 32) {
				if testing.AllocsPerRun(4, func() {
					if p.Mul4(got, b, z) != nil {
						panic("shape")
					}
				}) != 0 {
					t.Fatal("allocation")
				}
			}
			copy(cols, source)
		}
	}
}

func TestPivotAllIndices(t *testing.T) {
	for _, n := range []int{28, 32} {
		checkPivot(t, allUnionIndices(t, n), 128, 16, n)
	}
}

func TestPivotColumns(t *testing.T) {
	for n := 6; n <= 32; n++ {
		for _, d := range []int{1, n / 2, min(n, 16)} {
			var cols []byte
			for i := range n + 3 {
				start := len(cols)
				for j := range d {
					cols = append(cols, byte(255-7*((i+j)%n)))
				}
				slices.Sort(cols[start:])
			}
			checkPivot(t, cols, 256, d, n)
		}
	}
}

func TestPivotErrors(t *testing.T) {
	if (*Pivot)(nil).Mul4(nil, nil, nil) != ErrShape || (&Pivot{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	cols := make([]byte, 33)
	for j := range cols {
		cols[j] = byte(j)
	}
	for _, n := range []int{0, 5, 33} {
		if _, err := PackPivot(cols[:n], n, 128, 1, 3, Half6); err != ErrShape {
			t.Fatal(n)
		}
	}
	if _, err := PackPivot(cols[:17], 1, 128, 17, 3, Pivot8); err != ErrShape {
		t.Fatal("degree")
	}
	if _, err := PackPivot(cols[:16], 1, 128, 16, 3, Half6+1); err != ErrShape {
		t.Fatal("mode")
	}
}
