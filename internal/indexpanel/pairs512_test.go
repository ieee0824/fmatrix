package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/arbor"
)

func TestPairs512Shapes(t *testing.T) {
	a := make([]int8, 128)
	r, extra := batch512Recipe()
	for _, z := range []struct {
		m, k   int
		mode   Pairs512Mode
		recipe *arbor.Recipe
		more   []byte
	}{
		{0, 128, 0, &r, nil}, {1, 127, 0, &r, nil}, {2, 128, 0, &r, nil}, {1, 128, 0, nil, nil},
		{1, 128, PairsBatch + 1, &r, nil}, {1, 128, PairsTop, &r, extra[:511]},
		{1, 128, PairsTop, &arbor.Recipe{}, extra}, {1, 128, PairsTop, &r, append(extra, 0, 1)},
		{1, 128, PairsSerial, &r, []byte{0, 255}}, {1, 128, PairsBatch, &r, []byte{9, 9}},
		{1, 128, PairsOld3, &r, []byte{127, 0}},
	} {
		if q, e := PackPairs512(a, z.m, z.k, z.mode, z.recipe, z.more, 0, 0); e != ErrShape || q != nil {
			t.Fatal(z, e)
		}
	}
	for mode := PairsFour; mode <= PairsBatch; mode++ {
		q, e := PackPairs512(a, 1, 128, mode, &r, extra, 0, 0)
		if e != nil {
			t.Fatal(e)
		}
		n := q.WorkLen4()
		if n != 1024 && n != 512 {
			t.Fatal(n)
		}
		b, d, w := make([]int8, 512), make([]int32, 4), make([]uint32, n)
		if q.Mul4(d[:3], b, w) != ErrShape || q.Mul4(d, b[:511], w) != ErrShape || q.Mul4(d, b, w[:n-1]) != ErrShape {
			t.Fatal(mode)
		}
		a[78] = -1
		if _, e := PackPairs512(a, 1, 128, mode, &r, extra, 0, 0); e != ErrShape {
			t.Fatal(mode, "not binary")
		}
		a[78] = 0
	}
}

func TestPairs512Multiply(t *testing.T) {
	rng := rand.New(rand.NewPCG(61, 199))
	r, extra := batch512Recipe()
	for _, m := range []int{1, 17, 31, 32, 33, 255, 256, 257, 1041} {
		a := make([]int8, m*128)
		for i := range m {
			for j := range 128 {
				if j < i%129 || i == 0 && j < 2 || i >= 256 && rng.UintN(17) == 0 {
					a[128*i+j] = 1
				}
			}
		}
		for _, n := range []int{-1, 0, 15, 256} {
			v := r
			if n < 0 {
				v = arbor.Recipe{}
			}
			if n == 15 {
				for j := range 16 {
					v[2+j] = byte(61*j + 128)
				}
			}
			e := extra[:2*max(0, n)]
			var top []byte
			for mode := PairsFour; mode <= PairsBatch; mode++ {
				p, err := PackPairs512(a, m, 128, mode, &v, e, 0, 0)
				if err != nil {
					t.Fatal(m, n, mode, err)
				}
				q, err := PackPairs512(a, m, 128, mode, &v, e, -1, 128*m+1)
				if err != nil || !bytes.Equal(p.data, q.data) {
					t.Fatal(m, n, mode, "hints", err)
				}
				if mode == PairsTop {
					top = p.data
				}
				if mode == PairsBatch && !bytes.Equal(top, p.data) {
					t.Fatal("batch differs", m, n)
				}
				if p.BackingBytes() < p.Bytes() || p.WorkLen4() > 1024 {
					t.Fatal("space")
				}
				dst := make([]int32, m*4+2)
				work := make([]uint32, p.WorkLen4()+2)
				dst[0], dst[4*m+1] = 634, -31
				work[0], work[len(work)-1] = 42, 118
				b := make([]int8, 512)
				for rep := range 2 {
					for j := range b {
						b[j] = int8(127 - j*51)
						if rep == 0 {
							b[j] = -128
						}
					}
					want := make([]int32, 4*m)
					for i := range m {
						for j, x := range a[128*i : 128*i+128] {
							for c := range 4 {
								want[4*i+c] += int32(x) * int32(b[4*j+c])
							}
						}
					}
					if err := p.Mul4(dst[1:4*m+1], b, work[1:len(work)-1]); err != nil || !slices.Equal(want, dst[1:4*m+1]) {
						t.Fatal(m, n, mode, rep, err)
					}
					if work[0] != 42 || work[len(work)-1] != 118 || dst[0] != 634 || dst[4*m+1] != -31 {
						t.Fatal("guards")
					}
				}
				if m == 257 && n == 256 && testing.AllocsPerRun(5, func() { _ = p.Mul4(dst[1:4*m+1], b, work[1:len(work)-1]) }) != 0 {
					t.Fatal(mode, "allocated")
				}
			}
		}
	}
}

// A matching error in Go's reader and writer used to leave the Go
// product correct while the ARM reader interpreted the ID as a position.
func TestPairs512OldPosition(t *testing.T) {
	s := pairsRows{at: []int{0, 2, 3, 3, 4}, ids: []uint16{42, 255, 201, 55}}
	old := s.pack(0, PairsOldTop)
	if !bytes.Equal(old, s.pack(0, PairsTop)) || bytes.Equal(old, s.pack(0, PairsOld3)) {
		t.Fatal("oldtop encoding")
	}
	// Width one, source positions 1 and 3, then width two at 0.
	want := []byte{0, 146, 1, 1, 0, 110, 0, 3, 42, 254, 1, 0}
	if !bytes.Equal(old[:len(want)], want) {
		t.Fatal(old, want)
	}
}

func TestPairs512Codes(t *testing.T) {
	for w := 0; w <= 128; w++ {
		if got, h := width512(PairsTop, int(entry512(w))); got != w || h != -1 {
			t.Fatal(w, got, h)
		}
	}
	for t1 := 1; t1 <= 4; t1++ {
		for h := 0; h <= t1; h++ {
			if got, j := width512(PairsSave, 172+(t1-1)*(t1+2)/2+h); got != t1 || h != j {
				t.Fatal(t1, h, got, j)
			}
		}
	}
}
