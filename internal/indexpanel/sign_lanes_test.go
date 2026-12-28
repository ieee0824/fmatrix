package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

func TestSignLaneInputs(t *testing.T) {
	// Every bit position and every byte value, with neighbors ±1.
	a := make([]int8, 128)
	for i := range a {
		a[i] = int8((i&1)*2 - 1)
	}
	for i := range a {
		keep := a[i]
		for q := range 256 {
			a[i] = int8(q)
			word, flags := signTranspose(a[i&^31:])
			valid := q == 1 || q == 255
			if (flags&^0x02020202 == 0) != valid {
				t.Fatal(i, q, flags)
			}
			if valid && (word>>uint(i%32)&1) != uint32((a[i]+1)>>1) {
				t.Fatal(i, q, word)
			}
		}
		a[i] = keep
	}
	for i := range a {
		keep := a[i]
		a[i] = 0
		for _, arm := range []bool{false, true} {
			if p, e := PackTritSignsLanes(a, 1, 128, arm); p != nil || e != ErrShape {
				t.Fatal(i, e)
			}
			if p, e := PackSignPassesLanes(a, 1, 128, arm); p != nil || e != ErrShape {
				t.Fatal(i, e)
			}
			if p, e := PackSignSeamsLanes(a, 1, 128, 5, arm); p != nil || e != ErrShape {
				t.Fatal(i, e)
			}
		}
		a[i] = keep
	}
	for _, s := range [][2]int{{0, 128}, {1, 127}, {2, 128}, {4097, 128}} {
		if _, e := PackTritSignsLanes(a, s[0], s[1], true); e != ErrShape {
			t.Fatal(s)
		}
	}
	for _, mode := range []int{-1, seamModes} {
		if _, e := PackSignSeamsLanes(a, 1, 128, mode, true); e != ErrShape {
			t.Fatal(mode)
		}
	}
}

func TestSignLaneBytes(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 40))
	for _, m := range []int{1, 2, 3, 4, 5, 8, 17, 65, 130, 255, 1024, 4096} {
		for off := range 4 {
			a := make([]int8, 128*m+off)[off:]
			for i := range a {
				a[i] = -1
				row := i / 128
				if row == 1 || row >= 2 && row < 130 && i%128 == row-2 || row >= 130 && rng.Uint32()&1 == 1 {
					a[i] = 1
				}
			}
			a1, e1 := PackTritSigns(a, m, 128, 1)
			a2, e2 := PackSignPasses(a, m, 128, 1)
			a4, e4 := PackSignSeams(a, m, 128, seamShared4)
			if e1 != nil || e2 != nil || e4 != nil {
				t.Fatal("reference")
			}
			for _, arm := range []bool{false, true} {
				p, e := PackTritSignsLanes(a, m, 128, arm)
				if e != nil || p.mode != a1.mode || p.m != m || !bytes.Equal(p.data, a1.data) {
					t.Fatal(m, off, arm, 1)
				}
				q, e := PackSignPassesLanes(a, m, 128, arm)
				if e != nil || q.mode != a2.mode || q.m != m || !bytes.Equal(q.data, a2.data) {
					t.Fatal(m, off, arm, 2)
				}
				for _, mode := range []int{seamTurn, seamShared4} {
					v, e := PackSignSeamsLanes(a, m, 128, mode, arm)
					if e != nil || v.mode != mode || v.m != m || !bytes.Equal(v.data, a4.data) {
						t.Fatal(m, off, arm, 4)
					}
				}
			}
		}
	}
}
