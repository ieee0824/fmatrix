//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func suffixCheck(t *testing.T, a []int8, limit int, markers int) {
	t.Helper()
	m := len(a) / 128
	for _, mode := range []CodeMode{Code16Side, Code24} {
		for kind := ReplaceFive; kind <= GapThree; kind++ {
			s, err := PackSuffix(a, m, 128, mode, kind, limit)
			if err != nil {
				t.Fatal(err)
			}
			raw := slices.Clone(s.p.data)
			f, c, extra := s.Counts()
			if kind == GapThree && markers >= 0 && markers != extra {
				t.Fatalf("markers got %d want %d", extra, markers)
			}
			if kind != GapThree && extra != 0 || extra > (m-c)/255 {
				t.Fatalf("unexpected markers %d", extra)
			}
			if s.p.Mode() != CodeWide {
				cost := 9 + codePayload(mode, m) + 4*f + [3]int{9, 7, 4}[kind]*(c+extra)
				if s.Bytes() != cost || s.WorkLen4() != 520 {
					t.Fatal("incorrect plan size")
				}
			}
			out := make([]int32, 4*m+2)
			out[0], out[len(out)-1] = 123, -913
			w := make([]uint32, s.WorkLen4()+2)
			for i := range w {
				w[i] = 0x7ffe7934
			}
			b := make([]int8, 514)
			for rep := range 3 {
				rhs := b[1:513:513]
				for j := range rhs {
					rhs[j] = int8(73*j + 11)
					if rep == 1 {
						rhs[j] = 127
					}
					if rep == 2 {
						rhs[j] = -128
					}
				}
				run := func() {
					if err := s.Mul4(out[1:len(out)-1:len(out)-1], rhs, w[1:len(w)-1:len(w)-1]); err != nil {
						t.Fatal(err)
					}
				}
				run()
				if w[0] != 0x7ffe7934 || w[len(w)-1] != 0x7ffe7934 || out[0] != 123 || out[len(out)-1] != -913 || !slices.Equal(raw, s.p.data) {
					t.Fatal("corrupt guard or mutable plan")
				}
				for i := range m {
					var want [4]int32
					for j, x := range a[128*i : 128*i+128] {
						if x != 0 {
							for col := range 4 {
								want[col] += int32(rhs[4*j+col])
							}
						}
					}
					if got := *(*[4]int32)(out[4*i+1:]); got != want {
						t.Fatalf("mode=%d kind=%d m=%d row=%d got=%v want=%v", mode, kind, m, i, got, want)
					}
				}
				if m < 40 && testing.AllocsPerRun(3, run) != 0 {
					t.Fatal("product allocated")
				}
			}
		}
	}
}

func TestSuffixGaps(t *testing.T) {
	// Rows reading both terms in the entry to be recycled must still
	// see it intact on every invocation. Include a Z-only row.
	const m = 1281
	a := make([]int8, m*128)
	a[3], a[126], a[128+127] = 1, 1, 1
	for i, row := range []int{255, 510, 766, 1280} {
		for _, j := range [][]int{{6, 9, 12}, {6, 9, 12, 127}, {6, 9, 12, 15, 127}, {0, 3, 6, 126, 127}}[i] {
			a[row*128+j] = 1
		}
	}
	suffixCheck(t, a, 4, 4)
	suffixCheck(t, a, 3, 0)
}

func TestSuffixAllAndMixed(t *testing.T) {
	a, _ := codeRows(t)
	suffixCheck(t, a, 0, 0)
	rng := rand.New(rand.NewPCG(65536, 257))
	for _, m := range []int{1, 2, 3, 5, 12, 35, 4099} {
		data := make([]int8, m*128)
		for i := range m {
			for _, j := range rng.Perm(128)[:3+rng.IntN(3)] {
				data[128*i+j] = 1
			}
		}
		suffixCheck(t, data, m, -1)
		suffixCheck(t, data, m/4, -1)
	}
	if _, err := PackSuffix(a, 65536, 128, Code16, GapThree, 0); err != ErrShape {
		t.Fatal("unexpected mode")
	}
	if _, err := PackSuffix(a, 65536, 128, Code24, 3, 0); err != ErrShape {
		t.Fatal("unexpected repair")
	}
	if (*SuffixPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil plan accepted")
	}
}
