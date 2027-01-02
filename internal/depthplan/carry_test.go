package depthplan

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Every term has an identity here. Consider every subset of the
// unvisited terms at each call, and every retained subset at each
// boundary. There is no assumption about contiguous calls or turns.
func bruteCache(s Shape, plan []Turn, flexible bool) int {
	all := 1<<s.Inner - 1
	pop := func(a int) int { return bits.OnesCount(uint(a)) }
	scores := map[int]int{0: 0}
	used := 0
	for id, b := range plan {
		used += b.Rows
		free := int(s.Words) - used*s.Cols
		next := make(map[int]int)
		for old, v := range scores {
			for keep := range all + 1 {
				if id == len(plan)-1 && keep != 0 {
					break
				}
				var try func(int, int) bool
				try = func(i, seen int) bool {
					if i == len(b.Depths) {
						return seen == all
					}
					rem := all ^ seen
					for x := rem; x != 0; x = (x - 1) & rem {
						if !flexible && pop(x) != b.Depths[i] {
							continue
						}
						if pop(rem^x) < len(b.Depths)-1-i {
							continue
						}
						need := x | (old & rem) | (keep & seen)
						if b.Rows*pop(x)+s.Cols*pop(need) > free {
							continue
						}
						if try(i+1, seen|x) {
							return true
						}
					}
					return false
				}
				if try(0, 0) {
					next[keep] = max(next[keep], v+pop(keep))
				}
			}
		}
		scores = next
	}
	if score, ok := scores[0]; ok {
		return score
	}
	return -1
}

func checkCarry(t *testing.T, s Shape, turns []Turn, unit int) int {
	t.Helper()
	if turns == nil {
		return -1
	}
	prev, done := 0, 0
	for _, b := range turns {
		if b.Rows <= 0 || b.In != prev || b.Out < 0 || b.Out > s.Inner || b.Out%unit != 0 {
			t.Fatal("jump", s, turns)
		}
		done += b.Rows
		at := 0
		for _, d := range b.Depths {
			a, z := b.Window(s.Inner, at, d)
			usage := int64(done)*int64(s.Cols) + int64(z-a)*int64(s.Cols) + int64(d)*int64(b.Rows)
			if a < 0 || a > at || d < 1 || d%unit != 0 || z < at+d || z > s.Inner || usage > s.Words {
				t.Fatal("peak", s, turns, usage)
			}
			at += d
		}
		if at != s.Inner {
			t.Fatal("depth", s, turns)
		}
		prev = b.Out
	}
	if done != s.Rows || prev != 0 {
		t.Fatal("end", s, turns)
	}
	return int(Retained(turns))
}

func TestCarrySets(t *testing.T) {
	rng := rand.New(rand.NewPCG(612, 41))
	count := 0
	for k := 1; k <= 5; k++ {
		for range 250 {
			// The final band is deliberately tight in some tests.
			s := Shape{Cols: 1 + rng.IntN(4), Inner: k}
			var bands []Band
			var fixed []Turn
			for range 2 + rng.IntN(3) {
				m := rng.IntN(5) + 1
				s.Rows += m
				u := Turn{Rows: m}
				at := 0
				for i := 1; i <= k; i++ {
					if i == k || rng.IntN(2) == 0 {
						u.Depths = append(u.Depths, i-at)
						at = i
					}
				}
				fixed = append(fixed, u)
				bands = append(bands, Band{m, len(u.Depths), slices.Max(u.Depths)})
			}
			s.Words = int64(s.Rows*s.Cols + 1 + rng.IntN((s.Cols+6)*k))
			for _, flex := range []bool{false, true} {
				want := bruteCache(s, fixed, flex)
				sol := s.FixedCarry(fixed)
				if flex {
					sol = s.FlexibleCarry(bands, 1)
				}
				if got := checkCarry(t, s, sol, 1); got != want {
					t.Fatal(s, fixed, flex, sol, got, want)
				}
				if sol != nil {
					for i, b := range sol {
						if b.Rows != bands[i].Rows || len(b.Depths) != bands[i].Calls || !flex && !slices.Equal(b.Depths, fixed[i].Depths) {
							t.Fatal("schedule", s, fixed, sol)
						}
					}
				}
				count++
			}
		}
	}
	t.Log("exact mask comparisons", count)
}

func TestCarryGreedyTrap(t *testing.T) {
	s := Shape{Rows: 7, Cols: 1, Inner: 5, Words: 15}
	plan := []Band{{4, 3, 2}, {2, 2, 3}, {1, 2, 3}}
	a := s.FlexibleCarry(plan, 1)
	if checkCarry(t, s, a, 1) != 8 || a[0].Out != 3 || a[1].Out != 5 {
		t.Fatal(a)
	}
	fixed := []Turn{{Rows: 4, Depths: []int{2, 2, 1}}, {Rows: 2, Depths: []int{2, 3}}, {Rows: 1, Depths: []int{3, 2}}}
	b := s.FixedCarry(fixed)
	if checkCarry(t, s, b, 1) != 7 || b[0].Out != 4 || b[1].Out != 3 {
		t.Fatal(b)
	}
	if bruteCache(s, fixed, true) != 8 {
		t.Fatal("bad unrestricted optimum")
	}
	t.Log("fixed", b, "flexible", a)
}

func TestAlignedCarry(t *testing.T) {
	s := Shape{Rows: 8192, Cols: 64, Inner: 3072, Words: 8192 * 160}
	parts := s.FewestBands(27)
	fixed := make([]Turn, len(parts))
	for i, b := range parts {
		fixed[i].Rows = b.Rows
		for range b.Calls {
			fixed[i].Depths = append(fixed[i].Depths, b.Depth)
		}
	}
	if got := checkCarry(t, s, s.FixedCarry(fixed), 1); got != 2055 {
		t.Fatal("fixed", got)
	}
	last := -1
	for _, unit := range []int{512, 256, 128, 64, 32, 16, 8, 4, 2, 1} {
		a := s.FlexibleCarry(parts, unit)
		got := checkCarry(t, s, a, unit)
		if got < last || got < 2048 {
			t.Fatal(unit, got, last)
		}
		last = got
	}
	t.Log("maximum retained with integer terms", last)
}

func TestBadCarry(t *testing.T) {
	s := Shape{Rows: 7, Cols: 1, Inner: 5, Words: 15}
	for _, p := range [][]Turn{nil, {{Rows: 7}}, {{Rows: 8, Depths: []int{5}}}, {{Rows: 7, Depths: []int{4}}}, {{Rows: 7, Depths: []int{5}}}, {{Rows: 1, Depths: []int{1, 0, 4}}}} {
		if s.FixedCarry(p) != nil {
			t.Fatal(p)
		}
	}
	for _, p := range [][]Band{nil, {{7, 0, 0}}, {{7, 6, 1}}, {{7, 1, 5}}, {{4, 4, 2}}, {{8, 5, 1}}} {
		if s.FlexibleCarry(p, 1) != nil {
			t.Fatal(p)
		}
	}
	if s.FlexibleCarry([]Band{{7, 5, 1}}, 2) != nil {
		t.Fatal("bad depth unit")
	}
}
