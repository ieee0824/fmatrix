//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func localTrial(t *testing.T, a []int8, cap int) {
	t.Helper()
	m := len(a) / 128
	for _, mode := range []CodeMode{Code16Side, Code24} {
		var stream []byte
		for _, blocks := range []int{0, 1, 2, 8, 15} {
			p, err := PackLocalPatch(a, m, 128, mode, blocks, cap)
			if err != nil {
				t.Fatal(err)
			}
			original := slices.Clone(p.plan.data)
			if stream == nil {
				stream = original[1:]
			} else if !slices.Equal(stream, original[1:]) {
				t.Fatal("window changed stream")
			}
			n1, n3 := p.Counts()
			if n1+n3 > m {
				t.Fatal("overlapping corrections")
			}
			if primary, _ := p.layout(); primary != CodeWide {
				if p.Bytes() != 1+codePayload(mode, m)+4*((m+255)/256)+2*n1+4*n3 || p.WorkLen4() != 520 {
					t.Fatal("length")
				}
			}
			w, d := make([]uint32, p.WorkLen4()+2), make([]int32, 4*m+2)
			w[0], w[len(w)-1], d[0], d[4*m+1] = 123, 654, 12, 45
			streamB := make([]int8, 514)
			b := streamB[1:513:513]
			for rep := range 3 {
				for j := range b {
					b[j] = int8(37*j + 3)
					if rep == 1 {
						b[j] = -128
					}
					if rep == 2 {
						b[j] = 127
					}
				}
				run := func() {
					if err := p.Mul4(d[1:4*m+1:4*m+1], b, w[1:len(w)-1:len(w)-1]); err != nil {
						t.Fatal(err)
					}
				}
				run()
				if m <= 256 && testing.AllocsPerRun(2, run) != 0 {
					t.Fatal("allocated")
				}
				if !slices.Equal(original, p.plan.data) || w[0] != 123 || w[len(w)-1] != 654 || d[0] != 12 || d[4*m+1] != 45 {
					t.Fatal("overrun")
				}
				for i := range m {
					var want [4]int32
					for j, x := range a[128*i : 128*(i+1)] {
						if x != 0 {
							for c := range 4 {
								want[c] += int32(b[j*4+c])
							}
						}
					}
					if got := *(*[4]int32)(d[1+4*i:]); got != want {
						t.Fatal(mode, blocks, m, i, got, want)
					}
				}
			}
		}
	}
}

func TestLocalPatch(t *testing.T) {
	rng := rand.New(rand.NewPCG(128, 256))
	for _, m := range []int{1, 2, 255, 256, 257, 511, 512, 513, 2049, 4099} {
		a := make([]int8, 128*m)
		for i := range m {
			cols := [][]int{{6, 9, 12}, {6, 9, 12, 127}, {6, 9, 12, 15}, {6, 9, 12, 15, 127}, {3, 126}, {127}, nil}
			row := cols[i%len(cols)]
			if i >= 512 {
				row = rng.Perm(128)[:rng.IntN(6)]
			}
			for _, j := range row {
				a[128*i+j] = 1
			}
		}
		localTrial(t, a, m)
		if m&1 != 0 {
			localTrial(t, a, 0)
		}
	}
	for _, row := range [][]int{{6, 9, 12}, {6, 9, 12, 15, 127}, {127}, {}} {
		a := make([]int8, 256*128)
		for i := range 256 {
			for _, j := range row {
				a[i*128+j] = 1
			}
		}
		localTrial(t, a, 256)
	}
	// Every triple containing Z has an ordinary two-slot encoding.
	for a := 0; a < 126; a++ {
		for b := a + 1; b < 127; b++ {
			if _, ok := codeEncode(codeRow{byte(a), byte(b), 127, 128, 128}); !ok {
				t.Fatal(a, b)
			}
		}
	}
	for _, w := range []int{-1, 16} {
		if _, e := PackLocalPatch(make([]int8, 128), 1, 128, Code24, w, 1); e != ErrShape {
			t.Fatal("bad window")
		}
	}
	if _, e := PackLocalPatch(make([]int8, 128), 1, 128, Code16, 0, 1); e != ErrShape {
		t.Fatal("bad mode")
	}
	if (*LocalPatchPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
