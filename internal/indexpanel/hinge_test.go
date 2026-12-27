//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe)

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate the full permutation, computing the separation of every
// consecutive pair of centers from its two inward-facing arms.
func checkHingeOrder(t *testing.T, q []int) {
	t.Helper()
	got := hingeChoose(q, HingeFit)
	best, step := 1<<30, 0
	var permute func([]int, int)
	permute = func(a []int, k int) {
		if k == len(a) {
			p := 1
			for j := 1; j < len(a)-1; j += 2 {
				p = max(p, a[j]+a[j+1]+1)
			}
			w := a[0] + 1 + (len(a)/2-1)*p + a[len(a)-1]
			if w < best || w == best && p < step {
				best, step = w, p
			}
			return
		}
		for j := k; j < len(a); j++ {
			a[k], a[j] = a[j], a[k]
			permute(a, k+1)
			a[k], a[j] = a[j], a[k]
		}
	}
	permute(slices.Clone(q), 0)
	if got.words != best || got.pitch != step {
		t.Fatal(q, got, best, step)
	}
	seen := 0
	for j, x := range got.ids[:len(q)] {
		if x < 0 || x >= len(q) || seen&(1<<x) != 0 {
			t.Fatal("not a permutation")
		}
		seen |= 1 << x
		if j%2 == 1 && j+1 < len(q) && q[x]+q[got.ids[j+1]] >= got.pitch {
			t.Fatal("overlap")
		}
	}
}

func TestHingeOrder(t *testing.T) {
	for n := 2; n <= 6; n += 2 {
		q := make([]int, n)
		for v := range 1 << (2 * n) {
			for i := range n {
				q[i] = []int{0, 1, 64, 255}[(v>>(2*i))&3]
			}
			checkHingeOrder(t, q)
		}
	}
	rng := rand.New(rand.NewPCG(919, 77))
	for range 12 {
		q := make([]int, 8)
		for i := range q {
			q[i] = rng.IntN(256)
		}
		checkHingeOrder(t, q)
	}
}

func TestHingeMatrix(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261228, 16))
	for seq, m := range []int{1, 256, 256, 256, 271, 4093, 509} {
		a := make([]int8, m*128)
		for i := range m {
			for g := range 8 {
				x := 0
				switch seq {
				case 1:
					x = i // empty and all 255 nonempty masks
				case 2:
					x = i + 1 // 256 nonempty masks, must use 16 tables
				case 3:
					x = 257 * i // both halves use every byte
				case 4:
					if g%3 != 0 {
						x = 1 + rng.IntN(13+7*g)
					}
				case 5:
					x = rng.IntN(65536)
				case 6:
					x = (i%255 + 1) * 257
				}
				for d := range 16 {
					a[i*128+16*g+d] = int8((x >> d) & 1)
				}
			}
		}
		original := slices.Clone(a)
		var fit *HingePlan
		for mode := HingeRoom; mode <= HingeJoin; mode++ {
			plan, err := PackHinge(a, m, 128, mode)
			if err != nil || !slices.Equal(original, a) {
				t.Fatal("setup", seq, mode, err)
			}
			n := 16
			if mode == HingeJoin && seq != 2 && seq != 5 {
				n = 8
			}
			if plan.Groups() != n {
				t.Fatal("groups", seq, mode, n, plan.Groups())
			}
			if mode == HingeFit {
				fit = plan
			}
			if (mode == HingeByte || mode == HingeJoin && n == 16) && !slices.Equal(plan.data, fit.data) {
				t.Fatal("different table", seq, mode)
			}
			if seq == 0 && mode != HingeRoom && plan.WorkLen4() != 1024/n+n {
				t.Fatal("empty")
			}
			if seq == 3 && mode == HingeFit && plan.Pitch() != 511 {
				t.Fatal("all codes")
			}
			checkHinge(t, plan, a)
		}
	}
}

func checkHinge(t *testing.T, p *HingePlan, a []int8) {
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
				t.Fatal(p.Groups(), p.Pitch(), i, phase, want, got)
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

func TestHingeShape(t *testing.T) {
	var p *HingePlan
	if p.Mul4(nil, nil, nil) != ErrShape || (&HingePlan{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	a := make([]int8, 128)
	for _, v := range []struct {
		m, k int
		mode HingeMode
	}{
		{0, 128, HingeFit}, {1, 127, HingeByte}, {1, 128, HingeJoin + 1}, {2, 128, HingeJoin}, {int(^uint(0) >> 1), 128, HingeFit},
	} {
		if _, e := PackHinge(a, v.m, v.k, v.mode); e != ErrShape {
			t.Fatal("shape")
		}
	}
	a[127] = -1
	if _, e := PackHinge(a, 1, 128, HingeFit); e != ErrShape {
		t.Fatal("mask")
	}
}
