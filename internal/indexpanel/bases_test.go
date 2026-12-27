//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && basesprobe)

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Each address must match the stored order for every valid code.
// The ARM shifts must not depend on any bit of a neighboring byte.
func TestBasesShifts(t *testing.T) {
	for width := 1; width <= 256; width *= 2 {
		mask := uint32((width - 1) * 8)
		seen := make([]bool, 4*width)
		for j := range 4 {
			for rank := range width {
				code := rank
				if j == 0 || j == 3 {
					code = width - 1 - rank
				}
				want := [4]int{2*rank + 1, 2 * rank, 2*width + rank, 3*width + rank}[j]
				if seen[want] {
					t.Fatal("alias")
				}
				seen[want] = true
				for bit := -2; bit < 32; bit++ {
					var neighbor uint32
					if bit == -1 {
						neighbor = ^uint32(0)
					}
					if bit >= 0 {
						neighbor = 1 << bit
					}
					x := neighbor&^(uint32(255)<<(8*j)) | (uint32(code) << (8 * j))
					a := [4]uint32{(2*mask + 8) &^ (x << 4), (2 * mask) & (x >> 4), mask & (x >> 13), (2*mask + 8) &^ (x >> 21)}[j]
					if int(a)+(j/2)*width*16 != 8*want {
						t.Fatal(width, j, rank, x, a, want)
					}
				}
			}
		}
	}
}

func TestBasesProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(127, 136))
	for _, size := range []int{1, 2, 3, 4, 5, 8, 9, 16, 17, 32, 33, 64, 65, 128, 129, 255, 256} {
		for variant := range 3 {
			m := size
			if variant != 0 {
				m = 2*size - 1
			}
			a := make([]int8, m*128)
			total := 0
			for g := range 8 {
				q := size
				if variant == 2 && g > 0 {
					q = 1 + rng.IntN(size)
				}
				total += q
				step := rng.IntN(128)*2 + 1
				for i, idx := range rng.Perm(m) {
					r := idx % q
					mask := uint16(r * step)
					if variant != 0 {
						mask = ^mask
					}
					for l := range 16 {
						a[i*128+16*g+l] = int8(mask >> l & 1)
					}
				}
			}
			before := slices.Clone(a)
			for mode := BasesApart; mode <= BasesLaneFit; mode++ {
				p, e := PackBases(a, m, 128, mode)
				if e != nil || p.Bytes() != 24+8*m+2*total || !slices.Equal(a, before) {
					t.Fatal(m, variant, mode, e)
				}
				words := (p.WorkLen4() - 128) / 2
				if mode >= BasesLane256 {
					w := 1
					for w < size {
						w *= 2
					}
					if mode == BasesLane256 {
						w = 256
					}
					if p.Pitch() != 2*w || words != 8*w {
						t.Fatal(size, w, p.Pitch(), words)
					}
				} else if variant != 2 {
					want := 8 * size
					if mode == BasesOffset {
						want -= 3
					}
					if p.Pitch() != 2*size-1 || words != want {
						t.Fatal(size, mode, p.Pitch(), words)
					}
				}
				checkBases(t, p, a)
			}
		}
	}
}

func TestBasesReject257(t *testing.T) {
	a := make([]int8, 257*128)
	for i := range 257 {
		for j := range 9 {
			a[128*i+112+j] = int8((i + 1) >> j & 1)
		}
	}
	for mode := BasesApart; mode <= BasesLaneFit; mode++ {
		if _, err := PackBases(a, 257, 128, mode); err != ErrShape {
			t.Fatal(mode, err)
		}
	}
}

func checkBases(t *testing.T, p *BasesPlan, a []int8) {
	t.Helper()
	check := slices.Clone(p.data)
	b := make([]int8, 512)
	dst := make([]int32, 4*p.m+2)
	dst[0], dst[len(dst)-1] = 11, 22
	y := dst[1 : len(dst)-1]
	mem := make([]uint32, p.WorkLen4()+4)
	for phase := range 4 {
		for i := range b {
			b[i] = []int8{-128, 127, int8(i*53 + i/9), int8(i*17 - i/7)}[phase]
		}
		right := slices.Clone(b)
		for i := range mem {
			mem[i] = 0x379a3866
		}
		off := 2 - phase%2
		w := mem[off : off+p.WorkLen4()]
		if err := p.Mul4(y, b, w); err != nil {
			t.Fatal(err)
		}
		for i := range p.m {
			var want [4]int32
			for j, v := range a[i*128 : (i+1)*128] {
				for k := range 4 {
					want[k] += int32(v) * int32(b[4*j+k])
				}
			}
			if got := [4]int32(y[4*i:]); got != want {
				t.Fatal(p.data[0], p.Pitch(), i, phase, want, got)
			}
		}
		if mem[off-1] != 0x379a3866 || mem[off+len(w)] != 0x379a3866 || dst[0] != 11 || dst[len(dst)-1] != 22 ||
			!slices.Equal(p.data, check) || !slices.Equal(b, right) {
			t.Fatal("overwrite")
		}
		if p.Mul4(y[1:], b, w) != ErrShape || p.Mul4(y, b[1:], w) != ErrShape || p.Mul4(y, b, w[1:]) != ErrShape {
			t.Fatal("length")
		}
		if testing.AllocsPerRun(2, func() { p.Mul4(y, b, w) }) != 0 {
			t.Fatal("allocation")
		}
	}
}

func TestBasesShape(t *testing.T) {
	var p *BasesPlan
	if p.Mul4(nil, nil, nil) != ErrShape || (&BasesPlan{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	a := make([]int8, 128)
	for _, v := range []struct {
		m, k int
		mode BasesMode
	}{
		{0, 128, BasesLaneFit}, {1, 127, BasesApart}, {1, 128, BasesLaneFit + 1}, {2, 128, BasesLaneFit}, {int(^uint(0) >> 1), 128, BasesLaneFit},
	} {
		if _, e := PackBases(a, v.m, v.k, v.mode); e != ErrShape {
			t.Fatal("shape")
		}
	}
	a[127] = -1
	if _, e := PackBases(a, 1, 128, BasesLaneFit); e != ErrShape {
		t.Fatal("mask")
	}
}
