package lowbit

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Build the oracle directly from the original unsigned scales and
// the logical rows. No signs or encoded lengths are used in it.
func verifySegments(t *testing.T, m, k int, width func(int, int) int) {
	t.Helper()
	rng := rand.New(rand.NewPCG(203, 193))
	a, x := make([]int8, m*k), make([]int8, k)
	for i := range a {
		a[i] = int8(rng.IntN(15) - 7)
	}
	for i := range x {
		x[i] = int8(rng.Uint32())
	}
	want := make([]float32, m)
	var desc []Segment
	for i := 0; i < m; i += 8 {
		for start := 0; start < k; {
			w := width(i, start)
			n := min(w, k-start)
			z := Segment{Width: w}
			for r := range min(8, m-i) {
				scale := rng.Float32()
				if (r+len(desc))%5 == 0 {
					scale = math.Float32frombits(1 << 31)
				}
				z.Scale[r] = scale
				var dot int64
				for j := start; j < start+n; j++ {
					dot += int64(a[(i+r)*k+j]) * int64(x[j])
				}
				want[i+r] += float32(float32(dot) * scale)
			}
			desc = append(desc, z)
			start += n
		}
	}
	p, err := PackSegments(a, m, k, desc)
	if err != nil {
		t.Fatal(m, k, err)
	}
	rows, cols, groups := p.Dims()
	size := int64(4*((m+7)/8)*((k+15)&^15) + len(desc)*32)
	if size != p.Bytes() || rows != m || cols != k || groups != len(desc) {
		t.Fatal("storage", p.Bytes(), size)
	}
	var explicit []uint8
	for i, z := range desc {
		code := signCode(p.scale[8*i:])
		if 16<<code != z.Width {
			t.Fatal("sign encoding")
		}
		explicit = append(explicit, code)
	}
	clear(a)
	clear(desc)
	buf := make([]float32, m+2)
	buf[0], buf[m+1] = 123, -129
	got := buf[1 : m+1]
	if err := p.MulVec(got, x); err != nil || !slices.EqualFunc(got, want, func(a, b float32) bool { return math.Float32bits(a) == math.Float32bits(b) }) || buf[0] != 123 || buf[m+1] != -129 {
		t.Fatal("default product", m, k, err)
	}
	if testing.AllocsPerRun(2, func() { p.MulVec(got, x) }) != 0 {
		t.Fatal("default allocation")
	}
	for _, codes := range [][]uint8{nil, explicit} {
		clear(got)
		if err := p.mul(got, x, codes); err != nil || !slices.Equal(want, got) || buf[0] != 123 || buf[m+1] != -129 {
			t.Fatal("multiply", m, k, err, want[:min(m, 8)], got[:min(m, 8)])
		}
		if testing.AllocsPerRun(2, func() { p.mul(got, x, codes) }) != 0 {
			t.Fatal("allocation")
		}
	}
	if p.MulVec(got[:m-1], x) != ErrShape || p.MulVec(got, x[1:]) != ErrShape || !slices.Equal(got, want) {
		t.Fatal("length check")
	}
}

func TestSegments(t *testing.T) {
	for _, k := range []int{16, 32, 48, 64, 80, 96, 112, 128, 144, 176} {
		verifySegments(t, 16, k, func(i, start int) int {
			if i == 0 && start == 0 {
				return 64
			}
			return 1 << 19
		})
	}
	rng := rand.New(rand.NewPCG(33, 740))
	for _, d := range [][2]int{{1, 1}, {7, 19}, {9, 81}, {8, 64}, {32, 784}, {16, 1280}, {24, 4480}, {31, 4481}, {128, 4096}} {
		verifySegments(t, d[0], d[1], func(i, start int) int { return 16 << rng.IntN(7) })
	}
	for c := range 16 {
		// Every code with a short final group and arbitrary leading lengths.
		verifySegments(t, 16, 512, func(i, start int) int {
			if start == 0 {
				return 64
			}
			return 16 << c
		})
	}
	verifySegments(t, 8, 1<<19, func(i, start int) int { return 1 << 19 })
}

func TestSegmentReject(t *testing.T) {
	a := make([]int8, 16*32)
	for _, w := range []int{-1, 0, 8, 24, 48, 1 << 20} {
		if _, err := PackSegments(a, 16, 32, []Segment{{Width: w}, {Width: 32}}); err != ErrShape {
			t.Fatal(w, err)
		}
	}
	for _, desc := range [][]Segment{nil, {{Width: 32}}, {{Width: 16}, {Width: 16}}, {{Width: 32}, {Width: 32}, {Width: 16}}} {
		if _, err := PackSegments(a, 16, 32, desc); err != ErrShape {
			t.Fatal(desc, err)
		}
	}
	desc := []Segment{{Width: 32}, {Width: 32}}
	for _, bad := range []float32{-1, float32(math.Inf(1)), float32(math.NaN())} {
		desc[0].Scale[4] = bad
		if _, err := PackSegments(a, 16, 32, desc); err != ErrScale {
			t.Fatal(bad, err)
		}
	}
	desc[0].Scale[4] = 1
	for _, bad := range []int8{-8, 8, -128, 127} {
		a[0] = bad
		if _, err := PackSegments(a, 16, 32, desc); err != ErrValue {
			t.Fatal("value", bad, err)
		}
	}
}
