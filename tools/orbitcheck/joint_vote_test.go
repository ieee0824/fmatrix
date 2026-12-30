package main

import (
	"math/bits"
	"testing"
)

// These small oracles do not call orbit. Vertices are 0 (the zero
// column) and 1..n. Both signs are distinct parallel edges.
type jointEdge struct {
	u, v, sign int
}

func jointEdges(n int, signs bool) []jointEdge {
	var edges []jointEdge
	for v := 1; v <= n; v++ {
		for u := range v {
			edges = append(edges, jointEdge{u, v, 1})
			if signs && u != 0 {
				edges = append(edges, jointEdge{u, v, -1})
			}
		}
	}
	return edges
}

// Enumerate n-edge subsets and check reachability, including for the
// fixed number of links variant. n <= 3 here.
func jointTrees(edges []jointEdge, n int) [][]int {
	var trees [][]int
	for subset := range 1 << len(edges) {
		if bits.OnesCount(uint(subset)) != n {
			continue
		}
		reached := 1
		for range n {
			for j, e := range edges {
				both := 1<<e.u | 1<<e.v
				if subset>>j&1 != 0 && reached&both != 0 {
					reached |= both
				}
			}
		}
		if reached == 1<<(n+1)-1 {
			var tree []int
			for j := range edges {
				if subset>>j&1 != 0 {
					tree = append(tree, j)
				}
			}
			trees = append(trees, tree)
		}
	}
	return trees
}

func jointDiff(a []int64, m, n int, e jointEdge) []int64 {
	x := make([]int64, m)
	for i := range x {
		x[i] = a[i*n+e.v-1]
		if e.u != 0 {
			x[i] -= int64(e.sign) * a[i*n+e.u-1]
		}
	}
	return x
}

// Directly try 0 and every possible observed constant in either side
// of the split. Return misses alone, then misses plus paid shifts.
func jointTerms(x []int64, split int) (int, int) {
	var misses, paid int
	for b := range 2 {
		r, p := len(x), len(x)
		for k := -1; k < len(x); k++ {
			var shift int64
			if k >= 0 {
				shift = x[k]
			}
			s := 0
			for i, v := range x {
				if split>>i&1 == b && v != shift {
					s++
				}
			}
			r = min(r, s)
			if shift != 0 {
				s++
			}
			p = min(p, s)
		}
		misses += r
		paid += p
	}
	return misses, paid
}

const (
	jointOne = 1 << iota
	jointThree
	jointPinOne
	jointPinThree
)

// Bit i tests the outcome on row i. The orientation is shared by
// every row. Every exact-two candidate is obtained by pinning one
// member of each side AFTER applying the one- or three-vote rule.
func jointTests(samples [][]int64, m int) []int {
	all := 1<<m - 1
	trials := make([]int, all+1)
	one := func(mask int) {
		trials[mask] |= jointOne | jointThree
		trials[all^mask] |= jointOne | jointThree
	}
	one(0)
	for _, x := range samples {
		for k := -1; k < len(x); k++ {
			var value int64
			if k >= 0 {
				value = x[k]
			}
			mask := 0
			for i, z := range x {
				if z == value {
					mask |= 1 << i
				}
			}
			one(mask)
		}
	}
	var tests []int
	for mask, flags := range trials {
		if flags&jointOne != 0 {
			tests = append(tests, mask)
		}
	}
	// Repeated tests yield a single test, already marked.
	for i, a := range tests {
		for j, b := range tests[:i] {
			for _, c := range tests[:j] {
				trials[a&b|a&c|b&c] |= jointThree
			}
		}
	}
	for x, flags := range trials {
		if flags&jointThree == 0 {
			continue
		}
		for i := range m {
			for j := range m {
				if i != j {
					mask := (x | 1<<i) &^ (1 << j)
					trials[mask] |= (flags & (jointOne | jointThree)) << 2
				}
			}
		}
	}
	return trials
}

type jointBest struct {
	opt, one, three int
}

// Return the best Arithmetic costs for at most two groups, free w.
// Also check both objectives for every exact w and with two required
// nonempty groups. Every competing partition gets every signed tree.
func jointVoteCheck(t *testing.T, a []int64, m, n int, signs bool) jointBest {
	t.Helper()
	edges := jointEdges(n, signs)
	trees := jointTrees(edges, n)
	if n == 3 && (signs && len(trees) != 49 || !signs && len(trees) != 16) {
		t.Fatal("signed tree oracle", signs, len(trees))
	}
	samples := make([][]int64, len(edges))
	for i, e := range edges {
		samples[i] = jointDiff(a, m, n, e)
	}
	trials := jointTests(samples, m)
	// Index by w, exact-two flag, and objective. w=n means unrestricted.
	best := make([][2][2]jointBest, n+1)
	const inf = 1 << 24
	for i := range best {
		for j := range 2 {
			for k := range 2 {
				best[i][j][k] = jointBest{inf, inf, inf}
			}
		}
	}
	weight := make([][2]int, len(edges))
	for split, flags := range trials {
		for j, x := range samples {
			r, p := jointTerms(x, split)
			weight[j] = [2]int{r, 2 * p}
		}
		for _, tree := range trees {
			var w int
			var cost [2]int
			for _, j := range tree {
				if edges[j].u != 0 {
					w++
				}
				cost[0] += weight[j][0]
				cost[1] += weight[j][1]
			}
			cost[1] += w
			for exact := range 2 {
				if exact == 1 && (split == 0 || split == len(trials)-1) {
					continue
				}
				for _, index := range [2]int{w, n} {
					for mode, v := range cost {
						p := &best[index][exact][mode]
						p.opt = min(p.opt, v)
						if flags&(jointOne<<(2*exact)) != 0 {
							p.one = min(p.one, v)
						}
						if flags&(jointThree<<(2*exact)) != 0 {
							p.three = min(p.three, v)
						}
					}
				}
			}
		}
	}
	for w, perCount := range best {
		for exact, perMode := range perCount {
			for mode, p := range perMode {
				// 27*three <= (17 + 7*sqrt(7))*opt, without floats.
				v := int64(27*p.three - 17*p.opt)
				limit := int64(p.opt)
				if p.opt > p.three || p.three > p.one || p.one > 2*p.opt ||
					v*v > 343*limit*limit || p.one == inf {
					t.Fatalf("a=%v signs=%v w=%d exact=%d mode=%d prices=%+v", a, signs, w, exact, mode, p)
				}
			}
		}
	}
	return best[n][0][1]
}

func TestJointVotes(t *testing.T) {
	// Full 5x2 binary family, including repeated rows, the zero optimum
	// and constant columns. There are 32 labelled partitions per input.
	for mask := range 1 << 10 {
		a := make([]int64, 10)
		for i := range a {
			a[i] = int64(mask >> i & 1)
		}
		for _, signs := range []bool{false, true} {
			jointVoteCheck(t, a, 5, 2, signs)
		}
	}
	const low int64 = -1 << 63
	for _, signs := range []bool{false, true} {
		jointVoteCheck(t, []int64{
			low, low, -1, 1, low, 0, 2, 3, 5,
			-1, 2, low, 3, 0, 0, 0, low, 5,
		}, 6, 3, signs)
		// On this example a single predicate is strictly suboptimal,
		// even though each candidate gets a full tree refit.
		p := jointVoteCheck(t, []int64{
			1, 1, 0, 1, 0, 0, 0, 0, 1, 1, 0, 1,
			1, 1, 0, 1, 1, 1, 0, 1, 1,
		}, 7, 3, signs)
		if p != (jointBest{14, 15, 14}) {
			t.Fatal("one versus three tests", signs, p)
		}
	}
}
