//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func exerciseRepair(t *testing.T, cols []byte, m, k, d int, o RepairOptions, q, expectedSwaps, expectedRewrites int) *Repaired {
	t.Helper()
	input := slices.Clone(cols)
	p, ok := TryRepairProjection(input, m, k, d, o)
	if !ok {
		t.Fatal("candidate declined", m, k, d, o)
	}
	clear(input)
	swaps, rewrites := p.Repairs()
	if p.Dimension() != q || swaps != expectedSwaps || rewrites != expectedRewrites {
		t.Fatalf("dimension=%d swaps=%d rewrites=%d, want %d/%d/%d", p.Dimension(), swaps, rewrites, q, expectedSwaps, expectedRewrites)
	}
	if p.Bytes() != p.main.Bytes()+4*len(p.patch)+(d+4)*rewrites {
		t.Fatal("size")
	}
	dst := make([]int32, 4*m+1)
	b := make([]int8, 4*k)
	w := make([]uint32, p.WorkLen4()+1)
	dst[4*m], w[len(w)-1] = -159, 232
	rng := rand.New(rand.NewPCG(8493, 7782))
	fast := p.Accelerated()
	if p.fast || !fast.fast || fast.Bytes() != p.Bytes() || fast.WorkLen4() != p.WorkLen4() {
		t.Fatal("changed accelerated plan")
	}
	other := make([]int32, 4*m+1)
	for pass := 0; pass < 4; pass++ {
		for j := range b {
			switch pass {
			case 0:
				b[j] = -128
			case 1:
				b[j] = 127
			case 2:
				b[j] = int8(255*((j/4+j)%2) - 128)
			default:
				b[j] = int8(rng.Uint32())
			}
		}
		if err := p.Mul4(dst[:4*m], b, w); err != nil {
			t.Fatal(err)
		}
		if fast.Mul4(other[1:], b, w) != nil || !slices.Equal(other[1:], dst[:4*m]) || other[0] != 0 {
			t.Fatal("accelerated corrections", pass, m, k, d)
		}
		for i := 0; i < m; i++ {
			var answer [4]int32
			for _, x := range cols[d*i : d*(i+1)] {
				for j := range 4 {
					answer[j] += int32(b[4*int(x)+j])
				}
			}
			if *(*[4]int32)(dst[4*i:]) != answer {
				t.Fatalf("row %d, got %v, want %v", i, dst[4*i:4*i+4], answer)
			}
		}
		if dst[4*m] != -159 || w[len(w)-1] != 232 {
			t.Fatal("changed guard")
		}
	}
	if p.Mul4(dst, b, w) != ErrShape || p.Mul4(dst[:4*m], b[1:], w) != ErrShape ||
		len(w) > 1 && p.Mul4(dst[:4*m], b, w[:len(w)-2]) != ErrShape {
		t.Fatal("incomplete length check")
	}
	if n := testing.AllocsPerRun(3, func() {
		if p.Mul4(dst[:4*m], b, w) != nil {
			panic("valid input rejected")
		}
	}); n != 0 {
		t.Fatal("allocations", n)
	}
	return p
}

func TestRepairDirtyWindows(t *testing.T) {
	// Two ordinary affine bases of q pairs, with one different
	// contaminant in each window. Neither sample alone is clean.
	for _, d := range []int{4, 24, 25, 28, 29, 30, 31, 32} {
		var cols []byte
		for a := 0; a < 2; a++ {
			for row := 0; row < d+2; row++ {
				for j := 0; j < d; j++ {
					x := 2 * j
					if row == j+1 {
						x++
					}
					if row == d+1 && j == 2*a+1 {
						x -= 1
					}
					cols = append(cols, byte(x))
				}
			}
		}
		m := 2 * (d + 2)
		for _, compact := range []bool{false, true} {
			o := RepairOptions{Groups: 3, Windows: 2, RowsPerWindow: d + 2, MaxExceptions: 2, Compact: compact}
			a := exerciseRepair(t, cols, m, 2*d, d, o, d, 2, 0)
			o.Rewrite = true
			b := exerciseRepair(t, cols, m, 2*d, d, o, d, 0, 2)
			if a.Bytes()+2*d != b.Bytes() {
				t.Fatal("mismatched storage")
			}
			o.MaxExceptions = 1
			if _, ok := TryRepairProjection(cols, m, 2*d, d, o); ok {
				t.Fatal("budget exceeded")
			}
			o.MaxExceptions = 2
			o.Separate = true
			if d == 32 {
				if _, ok := TryRepairProjection(cols, m, 2*d, d, o); ok {
					t.Fatal("single sample needs 33 dimensions")
				}
			} else {
				exerciseRepair(t, cols, m, 2*d, d, o, d+1, 0, 1)
			}
		}
	}
}

func TestRepairGaps(t *testing.T) {
	// Column 0 occurs only in the outliers. Include 255 in the
	// exchange, and exercise both sides of the 16-bit gap limit.
	cols := make([]byte, 4*65536+9)
	for i := range cols {
		cols[i] = 255
	}
	for _, i := range []int{65535, 131072, len(cols) - 1} {
		cols[i] = 0
	}
	o := RepairOptions{Groups: 3, Windows: 1, RowsPerWindow: 8, MaxExceptions: 3}
	p := exerciseRepair(t, cols, len(cols), 256, 1, o, 0, 3, 0)
	if len(p.patch) != 6 {
		t.Fatal("three patches and three gap markers expected", p.patch)
	}
	if p.patch[0] != 0xff00ffff || p.patch[1] != 65535 || p.patch[2] != 0xff000000 {
		t.Fatal("gap encoding", p.patch)
	}
}

func TestRepairFallback(t *testing.T) {
	cols := []byte{0, 1, 2, 3, 0, 1, 2, 4, 0, 2, 3, 4, 0, 1, 2, 3, 5, 7, 12, 255, 0, 1, 4, 255}
	o := RepairOptions{Groups: 4, Windows: 1, RowsPerWindow: 2, MaxExceptions: 3, Compact: true}
	exerciseRepair(t, cols, 6, 256, 4, o, 1, 2, 1)
}

func TestRepairMembership(t *testing.T) {
	// Equal weights for columns 1 and 2. Original row already has 2.
	// The hash chain tries that column first and must continue to 1.
	var v smallCheck
	v.weight[1] = 17
	v.weight[2] = 17
	v.weight[3] = 32
	c := smallChart{active: []byte{1, 2, 3}}
	r := repairMap{}
	r.init(&c, &v)
	if a, b, ok := r.exchange([]byte{2, 3}, 15, &v); !ok || a != 3 || b != 1 {
		t.Fatal(a, b, ok)
	}
	if _, _, ok := r.exchange([]byte{1, 2, 3}, 15, &v); ok {
		t.Fatal("exchanged into occupied column")
	}
}

func TestRepairRefusal(t *testing.T) {
	if (*Repaired)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil plan")
	}
	ok := RepairOptions{Groups: 3, Windows: 1, RowsPerWindow: 1, MaxExceptions: 0}
	for _, xs := range [][]byte{nil, {0, 1, 1, 0}, {0, 1, 1, 1}, {0, 1, 2, 4}, {0, 1, 1, 2}} {
		if _, got := TryRepairProjection(xs, 2, 4, 2, ok); got {
			t.Fatal("invalid data or budget", xs)
		}
	}
	for _, o := range []RepairOptions{
		{}, {Windows: 1, RowsPerWindow: 1},
		{Groups: 6, Windows: 1, RowsPerWindow: 1},
		{Groups: 3, Windows: 3, RowsPerWindow: 1},
		{Groups: 3, Windows: 1, RowsPerWindow: 1, MaxExceptions: -1},
	} {
		if _, got := TryRepairProjection([]byte{0, 1, 0, 1}, 2, 4, 2, o); got {
			t.Fatal(o)
		}
	}
}
