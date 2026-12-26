package rankpack

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestGapCycleWords(t *testing.T) {
	r := rand.New(rand.NewPCG(935, 17))
	var machine GapMachine
	for it := 0; it < 160; it++ {
		k := 3 + r.IntN(5)
		d := make([]uint32, k-1)
		for j := range d {
			d[j] = uint32(j+1) + r.Uint32N(uint32(15-j))
		}
		slices.Sort(d)
		machine.build(d)
		for sample := 0; sample < 8; sample++ {
			var points []uint32
			threshold := r.Uint32N(100)
			phase, gr, gc := uint32(0), 0, 0
			for i := 511; i >= 0; i-- {
				if r.Uint32N(100) >= threshold {
					phase = machine.edges[phase][0]
					continue
				}
				points = append(points, uint32(i))
				phase = machine.edges[phase][1] >> 2
				state := machine.states[phase]
				if (state>>16)&1 == 0 {
					gr++
				}
				if state&65535 == 0 {
					gc++
				}
			}
			slices.Reverse(points)
			if got := len(PackDistances(points, d)); got != gr {
				t.Fatalf("R got=%d want=%d d=%v", gr, got, d)
			}
			if got := consecutive(points, d); got != gc {
				t.Fatalf("C got=%d want=%d d=%v", gc, got, d)
			}
		}
	}
}

func TestGapCycleWitness(t *testing.T) {
	var machine GapMachine
	for _, d := range [][]uint32{{3, 7, 15}, {1, 2, 6, 8, 10, 15}, {1, 2, 3, 9, 10, 11}, {2, 4, 5, 11, 13, 14}, {1, 3, 4, 10, 11, 12}} {
		for _, count := range []int{0, 1, 15, 32, 37, 49, 117, 200, 4096} {
			c, ok := machine.Analyze(d, 256)
			if !ok {
				t.Fatal(d)
			}
			p, ok := machine.Example(d, count, 256)
			if !ok || len(p) > 0 && p[len(p)-1] >= uint32(count) {
				t.Fatal("invalid example")
			}
			got := len(PackDistances(p, d)) - consecutive(p, d)
			if uint64(got) != c.At(uint64(count)) {
				t.Fatalf("d=%v n=%d got=%d", d, count, got)
			}
		}
	}
	for _, d := range [][]uint32{{1, 2, 6, 8, 10, 15}, {3, 7, 16}} {
		if _, ok := machine.Analyze(d, 2); ok {
			t.Fatal("insufficient budget accepted")
		}
	}
}

func TestGapCycleAlternation(t *testing.T) {
	var m GapMachine
	for _, d := range [][]uint32{{3, 7, 15}, {1, 2, 6, 8, 10, 15}, {1, 2, 8, 10, 12, 15}, {1, 15, 15, 15, 15, 15}, {1, 2, 3, 4, 5, 15}} {
		c, ok := m.Analyze(d, 512)
		if !ok {
			t.Fatal("no repeat", d)
		}
		var a []int
		for j := 1; j <= 200; j++ {
			if c.At(uint64(j)) > c.At(uint64(j-1)) {
				a = append(a, j)
			}
		}
		t.Logf("d=%v states=%d start=%d period=%d gain=%d proof=%d+%d rise=%v", d, c.States, c.Start, c.Period, c.Gain, c.CheckedFrom, c.CheckedPeriod, a)
		if slices.Equal(d, []uint32{1, 2, 6, 8, 10, 15}) && (c.Gain != 2 || c.Period != 35 || !slices.Equal(a[:6], []int{15, 32, 50, 67, 85, 102})) {
			t.Fatal("wrong two-step period", c)
		}
	}
}
