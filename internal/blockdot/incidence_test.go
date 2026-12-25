//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func crossedSupport(unique bool) []int8 {
	a := make([]int8, 64*512)
	for i := range 64 {
		bias := 0
		if unique {
			bias = i
		}
		for _, g := range []int{i / 8, 8 + i%8} {
			y := 128 + g
			if g >= 8 {
				y = 239 + g
			}
			for _, u := range []int{g, g + 16, g + 32, g + 48, y, g + 199, g + 215, g + 231} {
				j := i*512 + 4*(u/2) + u%2
				a[j] = int8((71*u+7+2*bias)%256-128) | 1
				a[j+2] = int8((97*u+4-2*bias)%256-128) | 1
			}
		}
	}
	return a
}

func TestIncidenceCrossed(t *testing.T) {
	for _, unique := range []bool{false, true} {
		a := crossedSupport(unique)
		cs, err := findIncidences(a, 64, 512)
		if err != nil {
			t.Fatal(err)
		}
		tokens, references := 0, 0
		for _, c := range cs {
			tokens += len(c.slots)
			references += len(c.rows)
		}
		want := [3]int{16, 128, 128}
		if unique {
			want = [3]int{64, 1024, 64}
		}
		if got := [3]int{len(cs), tokens, references}; got != want {
			t.Fatal(got, want)
		}
		// Read the actual groups emitted by the row-local solver.
		q, e := PackOctets4(a, 64, 512, RightPaired8)
		if e != nil || q.Groups() != 128 || q.Bytes() != 3328 {
			t.Fatal("local plan", e)
		}
		seen := map[[6]uint32]bool{}
		for words := q.p.sparse; len(words) > 0; words = words[6:] {
			seen[[6]uint32(words[:6])] = true
		}
		if len(seen) != 128 {
			t.Fatal("local dictionary", len(seen))
		}
	}
}

func TestIncidenceCollisions(t *testing.T) {
	s := incidenceIndex{bucket: []int{0}}
	for i := range 4096 {
		a := []uint32{uint32(i << 16), uint32(i<<16 | (1 + i%64))}
		if !s.intern(a, uint16(i)) {
			t.Fatal(i)
		}
	}
	if len(s.classes) != 64 {
		t.Fatal(len(s.classes))
	}
	for i, group := range s.classes {
		if len(group.slots) != 64 || !slices.Equal(group.rows, []uint16{0, uint16(i + 1)}) {
			t.Fatal(i, group)
		}
		for j, u := range group.slots {
			if int(u) != i+64*j {
				t.Fatal(i, j, u)
			}
		}
	}
}

// Independently partition using a bit mask of row numbers for each
// token, without the sorting or hashing used by the encoder.
func TestIncidenceClasses(t *testing.T) {
	rng := rand.New(rand.NewPCG(27, 3927))
	for trial := range 384 {
		m, k := 1+rng.IntN(64), 4*(1+rng.IntN(128))
		a := make([]int8, m*k)
		for i := range a {
			if rng.IntN(5) != 0 {
				continue
			}
			switch trial % 3 {
			case 0:
				a[i] = 1
			case 1:
				a[i] = int8(rng.IntN(3) - 1)
			case 2:
				a[i] = int8(rng.Uint32())
			}
		}
		type token struct {
			u    int
			x, y int8
		}
		positions := map[token]uint64{}
		for i := range m {
			for j := 0; j < k; j += 4 {
				for d := range 2 {
					pos := i*k + j + d
					x, y := a[pos], a[pos+2]
					if x != 0 || y != 0 {
						positions[token{j/2 + d, x, y}] |= 1 << i
					}
				}
			}
		}
		want := map[uint64][]uint16{}
		for key, mask := range positions {
			want[mask] = append(want[mask], uint16(key.u))
		}
		cs, err := findIncidences(a, m, k)
		if err != nil || len(cs) != len(want) {
			t.Fatal(trial, err, len(cs), len(want))
		}
		for _, c := range cs {
			var mask uint64
			for _, i := range c.rows {
				mask |= 1 << i
			}
			r := want[mask]
			slices.Sort(r)
			if !slices.Equal(c.slots, r) || !slices.IsSorted(c.rows) {
				t.Fatal(trial, mask, r, c)
			}
			delete(want, mask)
		}
		if len(want) != 0 {
			t.Fatal("unclassified positions")
		}
	}
}
