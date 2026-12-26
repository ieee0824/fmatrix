package main

import (
	"math/bits"
	"testing"
)

// Independent of the first-counterexample induction. All cycle lengths
// and all forest profiles are admitted at each point of this boundary.
func TestExtraVertex(t *testing.T) {
	for r := 3; r <= 6; r++ {
		if !solveAndCheck(t, 3*r-1, r, 2*r-2) ||
			solveAndCheck(t, 3*r, r, 2*r-2) != (r <= 5) ||
			solveAndCheck(t, 3*r+1, r, 2*r-2) {
			t.Fatal("unexpected one-cycle boundary", r)
		}
	}
}

// Freeze C=L=r and two blue vertices per root. Each attached pair is
// either two leaves or a two-edge path. Count moves by explicit BFS.
func TestTwoBlueAtEachRoot(t *testing.T) {
	for _, r := range []int{4, 5} {
		for mask := range 1 << r {
			tree := ""
			for j := range r {
				if mask>>j&1 != 0 {
					tree += "RBB..."
				} else {
					tree += "RB.B.."
				}
			}
			graph, red, cycle := materialize(tree)
			d := distance(graph, red)
			if len(cycle) != r || len(graph) != 3*r || d < 0 ||
				(d <= 2*r-2) != (mask == 0) {
				t.Fatal("two blue vertices at each root", r, mask, d)
			}
		}
	}
}

// The r+1 red edges form K4 less one edge or K2,3. Attach one blue
// leaf per incident red edge. Also remove a leaf at every possible root.
func TestTwoCyclesOnFourAndFive(t *testing.T) {
	for _, r := range []int{4, 5} {
		for remove := -1; remove < r; remove++ {
			g := make([]int, r)
			join := func(i, j int) {
				g[i] |= 1 << j
				g[j] |= 1 << i
			}
			for i := range r {
				for j := range i {
					if r == 4 && i == 3 && j == 2 || r == 5 && (i < 2 || j >= 2) {
						continue
					}
					join(i, j)
				}
			}
			for i := range r {
				n := bits.OnesCount(uint(g[i]))
				if i == remove {
					n--
				}
				for range n {
					g = append(g, 0)
					join(i, len(g)-1)
				}
			}
			if d := distance(g, (1<<r)-1); d < 0 || d > 2*r-2 {
				t.Fatalf("r=%d remove=%d D=%d", r, remove, d)
			}
		}
	}
}

// Verify each upper bound in FIVE by actual moves. Repeat an odd blue
// count with each possible choice of the root that loses one leaf.
func TestFiveRemaining(t *testing.T) {
	for m := 13; m <= 16; m++ {
		for drop := 0; drop < 5; drop++ {
			g := make([]int, 5)
			join := func(i, j int) { g[i] |= 1 << j; g[j] |= 1 << i }
			for i := range 5 {
				for j := range i {
					if m <= 14 && j >= 2 {
						continue
					}
					if m >= 15 && (i == 1 && j == 0 || i == 3 && j == 2) {
						continue
					}
					join(i, j)
				}
			}
			for i := range 5 {
				d := bits.OnesCount(uint(g[i]))
				if m%2 == 1 && i == drop {
					d--
				}
				for range d {
					g = append(g, 0)
					join(i, len(g)-1)
				}
			}
			total := 0
			for _, x := range g {
				total += bits.OnesCount(uint(x))
			}
			if d := distance(g, 31); d < 0 || d > 8 || len(g) != 5+m || total != 2*((3*m+1)/2) {
				t.Fatal("five", m, drop, d, len(g), total)
			}
			if m%2 == 0 {
				break
			}
		}
	}
}
