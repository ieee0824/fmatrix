//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRadiusSupport(t *testing.T) {
	for r := 0; r <= 6; r++ {
		size := 0
		for z := range 64 {
			if bits.OnesCount8(byte(z)) <= r {
				size++
			}
		}
		for _, v := range []struct {
			centers [8]byte
			worst   [7]int
		}{
			{lineColors[LayoutStep], [7]int{1, 4, 7, 8, 8, 8, 8}},
			{lineColors[LayoutCode], [7]int{1, 1, 3, 7, 8, 8, 8}},
			{boxColors, [7]int{1, 2, 4, 6, 8, 8, 8}},
		} {
			var counts [64]int
			for _, c := range v.centers {
				for x := range 64 {
					if bits.OnesCount8(byte(x)^c) <= r {
						counts[x]++
					}
				}
			}
			if slices.Max(counts[:]) != v.worst[r] {
				t.Fatal("peak", v, r, counts)
			}
			if v.centers != lineColors[LayoutStep] {
				excess := 0
				for _, n := range counts {
					excess += max(0, n-4)
				}
				if excess != max(0, 8*size-256) {
					t.Fatal("overflow", r, counts)
				}
			}
		}
		// All translated full balls have a unique center except the whole cube.
		for x := range 64 {
			var h [64]int
			for j := range 64 {
				if bits.OnesCount8(byte(j^x)) <= r {
					h[j] = 1
				}
			}
			want := x
			if r == 6 {
				want = 0
			}
			if int(radiusCenter(&h, false)) != want || int(radiusCenter(&h, true)) != want {
				t.Fatal(x, r)
			}
		}
	}
}

func TestRadiusFitAndOutliers(t *testing.T) {
	var hist [64]int
	for j := range 64 {
		if bits.OnesCount8(byte(j)) <= 2 {
			hist[j] = 1
		}
	}
	hist[3] += 5000
	if radiusCenter(&hist, false) != 0 || radiusCenter(&hist, true) != 3 {
		t.Fatal(hist)
	}
	// A lone complete-support outlier at every previously unseen line
	// makes radius 6 unavoidable. Fit then minimizes weighted distance.
	for j := range hist {
		hist[j] = max(1, hist[j])
	}
	if radiusCenter(&hist, false) != 3 {
		t.Fatal(hist)
	}
	rng := rand.New(rand.NewPCG(23, 6))
	for range 96 {
		hist = [64]int{}
		n := 1 + rng.IntN(50)
		sample := make([]byte, n)
		for i := range sample {
			sample[i] = byte(rng.IntN(64))
			hist[sample[i]]++
		}
		for _, vote := range []bool{true, false} {
			best, h, s := 0, 7, 7*n
			for x := range 64 {
				r, c := 0, 0
				for _, y := range sample {
					d := bits.OnesCount8(byte(x) ^ y)
					if !vote {
						r = max(r, d)
					}
					c += d
				}
				if r < h || (r == h && c < s) {
					best, h, s = x, r, c
				}
			}
			if int(radiusCenter(&hist, vote)) != best {
				t.Fatal(vote, sample, best)
			}
		}
	}
}

func TestRadiusProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(128, 4))
	for _, m := range []int{1, 15, 63, 257, 4093} {
		a := make([]int8, m*128)
		for i := range a {
			a[i] = int8(rng.IntN(2))
		}
		for mode := RadiusZero; mode <= RadiusBox; mode++ {
			p, err := PackRadii(a, m, 128, mode)
			if err != nil || p.Bytes() != 16+16*m || p.WorkLen4() != 8192 {
				t.Fatal(mode, err)
			}
			before := slices.Clone(p.data)
			for j, v := range p.data[16:] {
				if p.data[j%16]&3 != 0 {
					t.Fatal(mode, "intra-line")
				}
				for k := range 8 {
					if (v^p.data[j%16])>>k&1 != byte(a[j*8+k]) {
						t.Fatal(mode, "wrong inverse")
					}
				}
			}
			w := make([]uint32, 8193)
			d := make([]int32, 4*m+1)
			w[8192] = 0xf00d1234
			d[4*m] = -15032
			for pass := range 2 {
				b := make([]int8, 512)
				for i := range b {
					b[i] = int8(rng.IntN(256))
				}
				if pass == 0 {
					for i := range b {
						b[i] = []int8{-128, 127, -1, 0}[i%4]
					}
				}
				want := make([]int32, 4*m)
				for i, v := range a {
					if v == 0 {
						continue
					}
					for l := range 4 {
						want[(i/128)*4+l] += int32(b[i%128*4+l])
					}
				}
				for j := range w[:8192] {
					w[j] = uint32(987654321 + j)
				}
				if p.Mul4(d[:4*m], b, w) != nil || !slices.Equal(d[:4*m], want) || !slices.Equal(p.data, before) || w[8192] != 0xf00d1234 || d[4*m] != -15032 {
					t.Fatal(mode, m, pass)
				}
				if p.Mul4(d, b, w) != ErrShape || p.Mul4(d[:4*m], b, w[:8191]) != ErrShape || p.Mul4(d[:4*m], b[1:], w) != ErrShape {
					t.Fatal("shape")
				}
			}
		}
	}
	a := make([]int8, 128)
	for _, shape := range [][3]int{{-1, 128, 0}, {1, 127, 1}, {2, 128, 1}, {1, 128, 6}} {
		if _, err := PackRadii(a, shape[0], shape[1], RadiusMode(shape[2])); err != ErrShape {
			t.Fatal(shape)
		}
	}
	for _, v := range []int8{-1, 2} {
		a[127] = v
		if _, err := PackRadii(a, 1, 128, RadiusFit); err != ErrShape {
			t.Fatal("binary")
		}
	}
	if (*RadiusPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
