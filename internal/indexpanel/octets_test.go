//go:build !armprobe || (octetprobe && twinsprobe && rotorprobe)

package indexpanel

import (
	"slices"
	"testing"
)

func TestOctetPack(t *testing.T) {
	for _, k := range []int{8, 16, 24, 32, 40, 72, 104, 120, 128} {
		for _, off := range []int{0, 1, 2, 3} {
			// Repeat the entire byte alphabet in each position of a word.
			const m = 259
			a := make([]int8, off+m*k)[off:]
			for i := range m {
				for j := range k {
					a[i*k+j] = int8(((i + 79*(j/8)) >> (j % 8)) & 1)
				}
			}
			original := slices.Clone(a)
			for _, rotate := range []bool{false, true} {
				if rotate && k%16 != 0 {
					continue
				}
				for _, native := range []bool{false, true} {
					out, e := packOctets(a, m, k, rotate, native)
					if e != nil || len(out) != m*k/8 || !slices.Equal(original, a) {
						t.Fatalf("packing %d %d %v %v", k, off, rotate, native)
					}
					for i, x := range out {
						expected := byte(i/(k/8) + 79*(i%(k/8)))
						if rotate && i&1 == 0 {
							expected = -expected
						}
						if x != expected {
							t.Fatalf("pack k=%d off=%d index=%d got=%02x want=%02x", k, off, i, x, expected)
						}
					}
				}
			}
		}
	}
}

func TestOctetInvalid(t *testing.T) {
	a := make([]int8, 256)
	for j := range a {
		for _, bad := range []int8{2, 4, 8, 16, 32, 64, 127, -128, -1} {
			a[j] = bad
			if p, e := PackWordTwins(a, 2, 128, 4, true); p != nil || e != ErrShape {
				t.Fatal(j, bad, "straight")
			}
			if p, e := PackWordRotor(a, 2, 128); p != nil || e != ErrShape {
				t.Fatal(j, bad, "rotated")
			}
		}
		a[j] = 0
	}
	for _, c := range [][2]int{{0, 128}, {2, 0}, {1, 256}, {32, 7}, {3, 128}, {-1, 128}, {int(^uint(0) >> 1), 128}} {
		if p, err := packOctets(a, c[0], c[1], false, true); p != nil || err != ErrShape {
			t.Fatal(c)
		}
	}
	if _, e := packOctets(a, 32, 8, true, true); e != ErrShape {
		t.Fatal("odd stride")
	}
	if _, e := PackWordTwins(a, 2, 128, 7, true); e != ErrShape {
		t.Fatal("width")
	}
	if _, e := PackWordRotor(a, 4, 64); e != ErrShape {
		t.Fatal("shape")
	}
}

func TestOctetReusesPlans(t *testing.T) {
	const m = 261
	a := make([]int8, m*128)
	for i := range a {
		a[i] = int8((i*73 + i/19 + i/17) & 1)
	}
	for _, width := range []int{4, 8} {
		old, e := PackTwins(a, m, 128, TwinFast4+TwinMode(width/8))
		if e != nil {
			t.Fatal(e)
		}
		for _, native := range []bool{true, false} {
			p, e := PackWordTwins(a, m, 128, width, native)
			if e != nil || p.full.width != old.full.width || !slices.Equal(p.full.rows, old.full.rows) ||
				p.Bytes() != old.Bytes() || p.WorkLen4() != old.WorkLen4() {
				t.Fatal(width, native)
			}
		}
	}
	old, e := PackRotor(a, m, 8, RotorShared)
	if e != nil {
		t.Fatal(e)
	}
	p, e := PackWordRotor(a, m, 128)
	if e != nil || !slices.Equal(p.code, old.code) || p.mode != old.mode || p.width != old.width ||
		p.stride != old.stride || p.groups != old.groups || p.Bytes() != old.Bytes() || p.WorkLen4() != old.WorkLen4() {
		t.Fatal("rotor")
	}
}
