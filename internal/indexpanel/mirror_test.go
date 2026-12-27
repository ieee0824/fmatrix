//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

func TestMirrorProduct(t *testing.T) {
	rng := rand.New(rand.NewPCG(245, 497))
	full := os.Getenv("FMATRIX_MIRROR") == "full"
	for n := 6; n <= 22; n++ {
		for a := 3; 2*a <= n; a++ {
			m := colexBinomial(n, a)
			if !full && m > 20000 {
				continue
			}
			b := make([]int8, 4*n+1)[1:]
			for j := range b {
				b[j] = int8(rng.Uint32())
			}
			copy(b, []int8{-128, 127, -1, 0})
			expect, masks := colexReference(n, a, b)
			dst := make([]int32, 4*m+2)
			for mode := MirrorPath; mode <= MirrorLevel3; mode++ {
				p, e := NewMirror(n, a, mode)
				if e != nil || p.Rows() != m || p.Bytes() < 3 {
					t.Fatal(n, a, mode, e)
				}
				if p.level != nil {
					mirrorDepth(t, p, int(mode-MirrorLevel1)+1, masks)
				}
				work := make([]uint32, p.WorkLen4()+2)
				for _, native := range []bool{false, true} {
					for i := range dst {
						dst[i] = 789012
					}
					for i := range work {
						work[i] = 0xbac92efa
					}
					if e := p.mul(dst[1:len(dst)-1], b, work[1:], native); e != nil {
						t.Fatal(e)
					}
					if dst[0] != 789012 || dst[len(dst)-1] != 789012 || work[0] != 0xbac92efa || work[len(work)-1] != 0xbac92efa {
						t.Fatal("overrun", n, a, mode, native)
					}
					for i, want := range expect {
						if v := dst[i+1]; v != want {
							t.Fatal("lane", n, a, mode, native, i, v, want)
						}
					}
				}
			}
		}
	}
}

func mirrorDepth(t *testing.T, p *MirrorPlan, h int, masks []uint32) {
	t.Helper()
	n, a, m := p.n, p.a, p.m
	q := n - a
	if len(p.level.ops) != a*q || p.WorkLen4() != 4*n {
		t.Fatal("plan", n, a, h)
	}
	depth := make([]uint8, m)
	at := 1
	for _, op := range p.level.ops {
		start, l, id := int(op.from), int(op.code>>10), int(op.code&1023)
		if start+l > at || l == 0 || at+l > m {
			t.Fatal("bad parent", op)
		}
		var add, del uint32
		if id == n-1 && p.width > 0 {
			del = (1 << p.width) - 1
			add = del << p.first
			if p.width > h || l != 1 {
				t.Fatal("jump width", op)
			}
		} else {
			d := p.level.diffs[id]
			del = 1 << (d & 31)
			add = 1 << (d >> 5)
		}
		for j := range l {
			v, u := masks[at+j], masks[start+j]
			if v&^u != add || u&^v != del {
				t.Fatal("not exchange", op)
			}
			depth[at+j] = depth[start+j] + 1
		}
		at += l
	}
	want := a * q
	for step := 2; step <= min(a, q-1); step++ {
		worst := 0
		for k := step; k <= min(q, a+1); k++ {
			worst = max(worst, k*(k+1)/2-max(0, k-a)-(k-step)*(step-1)+(q-k)*(k-1))
		}
		want = min(want, worst)
	}
	for i := 1; i < q; i++ {
		s := 0
		for j := 0; j < h; j++ {
			s += max(0, i+1-j)
		}
		want = min(want, a*q-a*(a-1)/2-min(s-1, max(0, q-max(i, a-1))))
	}
	if at != m || int(slices.Max(depth)) != want {
		t.Fatal("depth", n, a, h, at, m, slices.Max(depth), want)
	}
}

func TestMirrorShape(t *testing.T) {
	for _, s := range [][2]int{{1, 1}, {5, 3}, {6, 2}, {6, 4}, {23, 3}, {-1, 0}} {
		if _, e := NewMirror(s[0], s[1], MirrorPath); e != ErrShape {
			t.Fatal(s)
		}
	}
	left := make([]int8, 120)
	_, masks := colexReference(6, 3, make([]int8, 24))
	for i, r := range masks {
		for j := range 6 {
			left[i*6+j] = int8(r >> j & 1)
		}
	}
	p, e := PackMirror(left, 20, 6, MirrorAllTable)
	if e != nil {
		t.Fatal(e)
	}
	for j := range left {
		left[j] ^= 1
		if _, e := PackMirror(left, 20, 6, MirrorAll); e != ErrShape {
			t.Fatal("bit", j)
		}
		left[j] ^= 1
	}
	for _, v := range []MirrorMode{0, MirrorLevel3 + 1} {
		if _, e := PackMirror(left, 20, 6, v); e != ErrShape {
			t.Fatal("mode", v)
		}
	}
	var z *MirrorPlan
	w, d, b := make([]uint32, p.WorkLen4()), make([]int32, 80), make([]int8, 24)
	if z.Mul4(d, b, w) != ErrShape || new(MirrorPlan).Mul4(d, b, w) != ErrShape ||
		p.Mul4(d[:79], b, w) != ErrShape || p.Mul4(d, b[:23], w) != ErrShape || p.Mul4(d, b, w[1:]) != ErrShape {
		t.Fatal("bad shapes")
	}
	if testing.AllocsPerRun(20, func() {
		if p.Mul4(d, b, w) != nil {
			t.Fatal("mul")
		}
	}) != 0 {
		t.Fatal("allocation")
	}
}
