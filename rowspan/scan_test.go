package rowspan

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

func brute(width, step int, slots []int, objective Objective) Choice {
	best := Choice{Cost: 1 << 30, Payload: 1 << 30}
	consider := func(start, length int) {
		remaining := 0
		for _, j := range slots {
			if j < start || j >= start+length {
				remaining++
			}
		}
		b, t := length*2+4*remaining, 54*(length/8)
		if length != 0 && remaining > 0 {
			b += 4
			t += 12
		}
		for r := remaining; r > 0; {
			if r >= 4 {
				t += 38
				r -= 4
			} else {
				t += 11
				r--
			}
		}
		a := []int{t, b, length, start}
		z := []int{best.Cost, best.Payload, best.Length, best.Start}
		if objective == Bytes {
			a[0], a[1] = a[1], a[0]
			z[0], z[1] = z[1], z[0]
		}
		if slices.Compare(a, z) < 0 {
			best = Choice{start, length, remaining, b, t}
		}
	}
	consider(0, 0)
	for lo := 0; lo < width; lo += step {
		for hi := lo + 8; hi <= ((width + 7) &^ 7); hi += 8 {
			consider(lo, hi-lo)
		}
	}
	return best
}
func compare(t *testing.T, width int, slots []int) {
	t.Helper()
	for _, step := range []int{1, 2} {
		for _, objective := range []Objective{Loops, Bytes} {
			got, err := Select(width, step, slots, objective)
			want := brute(width, step, slots, objective)
			if err != nil || got != want {
				t.Fatalf("width=%d step=%d objective=%d %v: got %+v (%v), want %+v", width, step, objective, slots, got, err, want)
			}
		}
	}
}

func TestExhaustive(t *testing.T) {
	var slots []int
	for width := 1; width <= 16; width++ {
		for mask := 0; mask < 1<<width; mask++ {
			slots = slots[:0]
			for j := range width {
				if mask>>j&1 != 0 {
					slots = append(slots, j)
				}
			}
			compare(t, width, slots)
		}
	}
}
func TestGapsAndTails(t *testing.T) {
	rng := rand.New(rand.NewPCG(81, 2359881))
	for test := range 1200 {
		width := 1 + rng.IntN(121)
		lo := rng.IntN(width)
		hi := lo + rng.IntN(width-lo+1)
		var slots []int
		for j := range width {
			if (j >= lo && j < hi && rng.IntN(7) != 0) || rng.IntN(28) < test%13 {
				slots = append(slots, j)
			}
		}
		compare(t, width, slots)
	}
}
func TestLongGaps(t *testing.T) {
	for _, width := range []int{4096, 32769, MaxWidth} {
		near := []int{3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, width - 1}
		c, err := Select(width, 1, near, Loops)
		if err != nil || c != (Choice{3, 16, 1, 40, 131}) {
			t.Fatal(width, c, err)
		}
		if testing.AllocsPerRun(10, func() { _, _ = Select(width, 1, near, Bytes) }) != 0 {
			t.Fatal("heap allocation")
		}
	}
}
func TestInvalidAndReuse(t *testing.T) {
	for _, p := range [][2]int{{0, 1}, {-1, 1}, {1, 0}, {3, 3}, {MaxWidth + 1, 2}} {
		if _, err := Select(p[0], p[1], nil, Loops); err != ErrInput {
			t.Fatal(p)
		}
	}
	if _, err := Select(1, 1, nil, 255); err != ErrInput {
		t.Fatal("objective")
	}
	var s Scan
	if _, err := s.Finish(); err != ErrInput {
		t.Fatal("zero")
	}
	for _, bad := range [][]int{{-1}, {1, 1}, {2, 1}, {15, 16}} {
		if s.Start(16, 2, Bytes) != nil {
			t.Fatal()
		}
		for _, j := range bad {
			_ = s.Add(j)
		}
		if _, err := s.Finish(); err != ErrInput {
			t.Fatal(bad)
		}
	}
	for n := 1; n <= 66; n++ {
		if s.Start(n, 1, Loops) != nil {
			t.Fatal()
		}
		for j := range n {
			if err := s.Add(j); err != nil {
				t.Fatal(err)
			}
		}
		c, err := s.Finish()
		if err != nil || c.Cost == 0 {
			t.Fatal(n, err)
		}
		if s.Add(0) != ErrInput {
			t.Fatal("closed")
		}
	}
}

func ExampleSelect() {
	slots := []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 61}
	choice, err := Select(64, 2, slots, Loops)
	if err != nil {
		panic(err)
	}
	fmt.Println(choice.Start, choice.Length, choice.Exceptions)
	// Output: 2 16 1
}
