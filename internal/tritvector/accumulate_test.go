package tritvector

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestAccumulatingPairs(t *testing.T) {
	rng := rand.New(rand.NewPCG(66, 220))
	sizes := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 31, 33, 509, 2032, 2040, 2048, 2056, 4095, 4096}
	for _, m := range sizes {
		a := make([]int8, 128*m)
		for i := range a {
			a[i] = int8(rng.IntN(3)) - 1
		}
		p, err := Pack(a, m, 2048)
		if err != nil {
			t.Fatal(err)
		}
		arena := bytes.Repeat([]byte{0xc1}, 32*m+9)
		q, err := p.CopyInto(arena[3 : 3+32*m])
		if err != nil || q.Bytes() != 32*m || q.BackingBytes() != 32*m || !bytes.Equal(q.data, p.data) {
			t.Fatal(m, err)
		}
		mem := make([]int32, 2*m+5)
		d := mem[1 : 1+2*m : 1+2*m]
		for i := range mem {
			mem[i] = int32(rng.Uint32())
		}
		want := slices.Clone(mem)
		b := make([]int8, 256)
		for op := range 4 {
			for i := range b {
				b[i] = int8(rng.Uint32())
			}
			b[0], b[1] = -128, 127
			if op == 1 || op == 2 {
				for i := range b {
					b[i] = -128
				}
			}
			for i, x := range a {
				for j := range 2 {
					want[1+2*(i/128)+j] += int32(x) * int32(b[2*(i%128)+j])
				}
			}
			if err = q.Add2(d, b); err != nil || !slices.Equal(mem, want) {
				t.Fatalf("m=%d pass=%d err=%v", m, op, err)
			}
		}
		if !bytes.Equal(q.data, p.data) || arena[2] != 0xc1 || arena[3+32*m] != 0xc1 {
			t.Fatal("mutated left", m)
		}
		if m <= 33 && testing.AllocsPerRun(6, func() {
			if q.Add2(d, b) != nil {
				panic("shape")
			}
		}) != 0 {
			t.Fatal("add allocates", m)
		}
	}
}

func TestAccumulatingPairsBounds(t *testing.T) {
	var nilPlan *Plan
	p, err := Pack(make([]int8, 128), 1, 4096)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]int8, 257)
	d := []int32{3, 4, 5}
	for _, q := range []*Plan{nilPlan, {}} {
		if q.Add2(d[:2], b[:256]) != ErrShape {
			t.Fatal("empty")
		}
		if _, err = q.CopyInto(nil); err != ErrShape {
			t.Fatal("empty clone")
		}
	}
	for _, n := range []int{0, 1, 3} {
		if p.Add2(d[:n], b[:256]) != ErrShape {
			t.Fatal("dst", n)
		}
	}
	for _, n := range []int{0, 255, 257} {
		if p.Add2(d[:2], b[:n]) != ErrShape {
			t.Fatal("right", n)
		}
	}
	if !slices.Equal(d, []int32{3, 4, 5}) {
		t.Fatal("dst changed")
	}
	for _, n := range []int{0, 31, 33} {
		if _, err = p.CopyInto(make([]byte, n)); err != ErrShape {
			t.Fatal("clone", n)
		}
	}
}
