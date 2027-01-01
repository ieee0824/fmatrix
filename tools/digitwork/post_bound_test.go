package digitwork

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// A node retains the history of lost integer precision even when two
// rounding errors cancel before the root.
type postBoundNode struct {
	truth, seen int
	inexact     bool
}

func postBoundAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func postBoundJoin(a, b postBoundNode, seen int) postBoundNode {
	return postBoundNode{
		truth:   a.truth + b.truth,
		seen:    seen,
		inexact: a.inexact || b.inexact || seen != a.seen+b.seen,
	}
}

// T = 2^p. At the first inexact addition, choose the sign so the
// exact subtree sum is at least T+1 and its rounded value at least T.
// If W <= 2T, all other leaves together have mass at most W-T-1 < T.
// After consuming s of that mass, T-s is a representable lower bound
// by monotonicity of rounding. Thus W+|seen| >= 2T+1 at the root.
// Conversely W+|truth| <= 2T bounds every subset sum by T.
func postBoundCheck(t *testing.T, limit, w int, v postBoundNode) {
	measured := w+postBoundAbs(v.seen) <= 2*limit
	exact := w+postBoundAbs(v.truth) <= 2*limit
	if measured != exact || measured && (v.inexact || v.truth != v.seen) {
		t.Fatalf("T=%d W=%d node=%+v measured=%t exact=%t", limit, w, v, measured, exact)
	}
}

// Round a signed integer to a binary significand of p bits, including
// its leading bit. Discarded bits are compared to exactly half an ulp.
func postBoundRound(x, p int) int {
	v := postBoundAbs(x)
	shift := bits.Len(uint(v)) - p
	if shift <= 0 {
		return x
	}
	q := v >> shift
	rem, half := v-(q<<shift), 1<<(shift-1)
	if rem > half || rem == half && q&1 != 0 {
		q++
	}
	if x < 0 {
		q = -q
	}
	return q << shift
}

func TestPostBoundTinyTrees(t *testing.T) {
	for p := 2; p <= 5; p++ {
		limit := 1 << p
		// Positive masses enumerate trees of every size and shape.
		// Zero leaves can be deleted. Include every exactly representable
		// integer leaf, even beyond T. Equal states of the same mass
		// are interchangeable as children.
		trees := make([][]postBoundNode, 2*limit+1)
		postBoundCheck(t, limit, 0, postBoundNode{})
		sharp := 0
		for w := 1; w <= 2*limit; w++ {
			states := make(map[postBoundNode]struct{})
			if postBoundRound(w, p) == w {
				states[postBoundNode{w, w, false}] = struct{}{}
				states[postBoundNode{-w, -w, false}] = struct{}{}
			}
			// Swapping two children leaves all three fields unchanged.
			for left := 1; left <= w/2; left++ {
				for _, a := range trees[left] {
					for _, b := range trees[w-left] {
						z := postBoundRound(a.seen+b.seen, p)
						states[postBoundJoin(a, b, z)] = struct{}{}
					}
				}
			}
			for v := range states {
				postBoundCheck(t, limit, w, v)
				if v.inexact && v.seen != v.truth && w+postBoundAbs(v.seen) == 2*limit+1 {
					sharp++
				}
				trees[w] = append(trees[w], v)
			}
		}
		if sharp == 0 {
			t.Fatalf("no sharp counterexample for p=%d", p)
		}
	}
}

// Explicit float32 rounding at each node models one addition of two
// representable integer operands. Also check the integer simulator.
func postBoundAdd32(t *testing.T, a, b postBoundNode) postBoundNode {
	got := int(float32(float32(a.seen) + float32(b.seen)))
	if want := postBoundRound(a.seen+b.seen, 24); got != want {
		t.Fatalf("%d + %d rounded to %d, simulator got %d", a.seen, b.seen, got, want)
	}
	return postBoundJoin(a, b, got)
}

func TestPostBoundRoundedCancellation(t *testing.T) {
	const limit = 1 << 24
	// T+1 rounds down. The last addition rounds T+3 up, recovering
	// the correct result despite two inexact intermediate operations.
	for _, sign := range []int{-1, 1} {
		var root postBoundNode
		for _, x := range []int{limit, 1, 2, 1} {
			root = postBoundAdd32(t, root, postBoundNode{sign * x, sign * x, false})
		}
		postBoundCheck(t, limit, limit+4, root)
		if !root.inexact || root.truth != sign*(limit+4) || root.seen != root.truth {
			t.Fatal(sign, root)
		}
	}
}

func TestPostBoundPackedBoundary(t *testing.T) {
	const limit, b = 1 << 24, 195
	// Every term is a legal packed ternary triple times a right sign.
	// 441*b^2 + 42*b + 1 = T. The following extra unit rounds back
	// to T. The negative block has absolute mass T-2.
	for _, sign := range []int{-1, 1} {
		for extra := 0; extra <= 1; extra++ {
			var terms [1024]int
			n := 0
			put := func(count, x int) {
				for range count {
					terms[n] = sign * x
					n++
				}
			}
			put(441, b*b)
			put(42, b)
			put(1+extra, 1)
			put(440, -b*b)
			put(1, 1-b*b)
			put(42, -b)
			for _, reverse := range []bool{false, true} {
				var root postBoundNode
				w := 0
				for j := range terms {
					i := j
					if reverse {
						i = len(terms) - 1 - j
					}
					x := terms[i]
					w += postBoundAbs(x)
					root = postBoundAdd32(t, root, postBoundNode{x, x, false})
				}
				postBoundCheck(t, limit, w, root)
				want := postBoundNode{sign * (2 + extra), sign * 2, extra != 0}
				if reverse {
					want.seen, want.inexact = want.truth, false
				}
				if root != want || w != 2*limit-2+extra {
					t.Fatal(sign, extra, reverse, w, root, want)
				}
				if !reverse && w+postBoundAbs(root.seen) != 2*limit+extra {
					t.Fatal("boundary", sign, extra, w, root)
				}
				if !reverse && extra == 1 {
					// Rounding W and the sum to binary32 would accept
					// this incorrect result exactly at the threshold.
					bad := float32(float32(w) + float32(postBoundAbs(root.seen)))
					if bad != 2*limit || postBoundAbs(root.seen) <= 2*limit-w {
						t.Fatal("rounded comparison", w, root, bad)
					}
				}
			}
		}
	}
}

func TestPostBoundBinary32(t *testing.T) {
	const limit = 1 << 24
	rng := rand.New(rand.NewPCG(1024, 195))
	var largeAccepted, rounded, exactRejected int
	for _, b := range []int{127, 151, 161, 179, 195, 205, 211, 219} {
		for trial := range 32 {
			var nodes [1024]postBoundNode
			w, mass := 0, 0
			for i := range nodes {
				x, y, h := rng.IntN(3)-1, rng.IntN(3)-1, rng.IntN(3)-1
				packed := x + b*(y+b*h)
				v := rng.IntN(3) - 1
				switch trial % 6 {
				case 0, 1:
					v = 1
					if (packed < 0) != (trial%6 == 1) {
						v = -1
					}
				case 2:
					v = 0
				}
				w += postBoundAbs(packed)
				term := packed * v
				mass += postBoundAbs(term)
				seen := int(float32(packed) * float32(v))
				if seen != term {
					t.Fatal("leaf", packed, v, seen)
				}
				nodes[i] = postBoundNode{term, seen, false}
			}
			// Repeatedly choose two different remaining subtrees.
			for n := len(nodes); n > 1; n-- {
				i := rng.IntN(n)
				nodes[i], nodes[n-1] = nodes[n-1], nodes[i]
				j := rng.IntN(n - 1)
				nodes[j] = postBoundAdd32(t, nodes[j], nodes[n-1])
			}
			root := nodes[0]
			// Both the true absolute mass and the one-sided row norm
			// are valid bounds, even when many right entries vanish.
			postBoundCheck(t, limit, mass, root)
			postBoundCheck(t, limit, w, root)
			switch {
			case root.inexact:
				rounded++
			case w+postBoundAbs(root.seen) > 2*limit:
				exactRejected++
			case w > limit:
				largeAccepted++
			}
		}
	}
	if largeAccepted == 0 || rounded == 0 || exactRejected == 0 {
		t.Fatal(largeAccepted, rounded, exactRejected)
	}
}
