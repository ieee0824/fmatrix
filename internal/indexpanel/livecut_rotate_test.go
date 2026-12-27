//go:build !armprobe

package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

// Check the coefficient of each input word modulo 2^16, including for
// programs with overwritten parents and repeated summands. No dependence
// on the learner's particular allocation strategy or SIMD routines.
func simulateRotations(p []byte, source byte) [256]uint16 {
	var state [256]uint16
	state[source] = 1
	for len(p) > 0 {
		state[p[0]] = state[p[1]] + state[p[2]]
		p = p[3:]
	}
	return state
}

func TestRotateCutPhysical(t *testing.T) {
	rng := rand.New(rand.NewPCG(92244, 9111))
	ids := []byte{0, 128, 255, 4, 5, 6, 127, 91}
	var changed, shorter int
	for n := range 4096 {
		k := 4 + n%5
		take := func() byte { return ids[rng.IntN(k)] }
		old := make([]byte, 3*(3+rng.IntN(45)))
		for i := range old {
			old[i] = take()
		}
		rows := []byte{2, take(), take(), 129, take()}
		q := rotateCutProgram(bytes.Clone(old), rows, 0)
		if len(q) > len(old) {
			t.Fatal(n, "length")
		}
		if !bytes.Equal(old, q) {
			changed++
		}
		if len(q) < len(old) {
			shorter++
		}
		for _, i := range ids[:k] {
			a, b := simulateRotations(old, i), simulateRotations(q, i)
			for _, z := range []byte{rows[1], rows[2], rows[4]} {
				if a[z] != b[z] {
					t.Fatal(n, i, z, old, q, a[z], b[z])
				}
			}
		}
	}
	if shorter == 0 || changed < shorter {
		t.Fatal("vacuous", changed, shorter)
	}
	t.Log("programs changed, fewer definitions", changed, shorter)
}

func TestRotateCutOverwrite(t *testing.T) {
	// 7=a+b, 8=a+c, 9=(a+b)+c. Both pair values survive. Rewriting
	// is invalid if the original value b has been overwritten. The
	// original a may disappear after 8 was written, but not before.
	for _, tc := range []struct {
		program []byte
		reduce  bool
	}{
		{[]byte{7, 1, 2, 8, 1, 3, 9, 7, 3}, true},
		{[]byte{7, 1, 2, 8, 1, 3, 2, 4, 5, 9, 7, 3}, false},
		{[]byte{7, 1, 2, 8, 1, 3, 1, 4, 5, 9, 7, 3}, true},
		{[]byte{7, 1, 2, 1, 4, 5, 8, 1, 3, 9, 7, 3}, false},
		{[]byte{7, 1, 2, 8, 1, 3, 3, 4, 5, 9, 7, 3}, false},
	} {
		q := rotateCutProgram(bytes.Clone(tc.program), []byte{9, 8, 1, 2, 3, 0}, 2)
		if (len(q) < len(tc.program)) != tc.reduce {
			t.Fatal(tc, q)
		}
		for i := byte(1); i <= 5; i++ {
			a, b := simulateRotations(tc.program, i), simulateRotations(q, i)
			for _, j := range []byte{9, 8, 1, 2, 3} {
				if a[j] != b[j] {
					t.Fatal(tc, i, j, q)
				}
			}
		}
	}
}

func verifyRotation(t *testing.T, p, q *LiveCutPlan, a []int8) {
	t.Helper()
	if q.Encoded() != p.Encoded() || q.Bytes() > p.Bytes() || q.WorkLen4() != p.WorkLen4() || q.Rules() > p.Rules() || p.Bytes()-q.Bytes() != 3*(p.Rules()-q.Rules()) {
		t.Fatal("cost", p.Bytes(), q.Bytes(), p.Rules(), q.Rules())
	}
	if p.Encoded() {
		start := p.start()
		if q.start() != start || !bytes.Equal(p.data[:9], q.data[:9]) ||
			!bytes.Equal(p.data[11:start], q.data[11:start]) ||
			!bytes.Equal(p.data[start+3*p.Rules():], q.data[start+3*q.Rules():]) {
			t.Fatal("fixed fields")
		}
		liveBasis(t, q, a)
	}
	expectColumnProduct(t, q, p.m, p.k, q.data, a)
}

func TestRotateCutStar(t *testing.T) {
	for _, blocks := range []int{1, 9} {
		a, p := liveStar(t, blocks)
		q, err := PackRotatedCut(a, p.m, p.k, RecutTwo, true)
		if err != nil || q.Rules() != 6*blocks {
			t.Fatalf("%d %v", blocks, err)
		}
		verifyRotation(t, p, q, a)
	}
	if q, err := PackRotatedCut([]int8{2}, 1, 1, RecutTwo, true); q != nil || err != ErrShape {
		t.Fatal("invalid input")
	}
}

func TestRotateCutFixtures(t *testing.T) {
	var decisions [2][4]int
	forRecutFixture(t, func(name string, a []int8, m, k int) {
		for _, mode := range liveModes {
			for _, rebase := range []bool{false, true} {
				p, e := PackLiveCut(a, m, k, mode, rebase)
				q, f := PackRotatedCut(a, m, k, mode, rebase)
				if e != nil || f != nil {
					t.Fatal(name, e, f)
				}
				verifyRotation(t, p, q, a)
				group := 0
				if m == 4099 {
					group = 1
				}
				d := &decisions[group]
				d[0]++
				if q.Rules() < p.Rules() {
					d[1]++
				}
				d[2] += p.Rules()
				d[3] += q.Rules()
			}
		}
	})
	t.Log("all, reduced, old sums, new sums", decisions)
}
