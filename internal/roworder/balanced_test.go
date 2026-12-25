package roworder

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

type scorePair struct{ refs, loop int64 }

func (v scorePair) combined() int64 { return 24*v.refs + v.loop }

// Enumerate every permutation, including every restart mask, on raw rows.
func eachSchedule(rows []int, check func(scorePair)) {
	var walk func(int, int, scorePair)
	walk = func(done, prior int, v scorePair) {
		if done == (1<<len(rows))-1 {
			check(v)
			return
		}
		for i, b := range rows {
			if done&(1<<i) != 0 {
				continue
			}
			n := bits.OnesCount(uint(b))
			mask := done | 1<<i
			walk(mask, b, scorePair{v.refs + int64(n), v.loop + int64(ARMStart(n))})
			if done != 0 {
				x, y := bits.OnesCount(uint(prior&^b)), bits.OnesCount(uint(b&^prior))
				walk(mask, b, scorePair{v.refs + int64(x+y), v.loop + int64(ARMChange(x, y))})
			}
		}
	}
	walk(0, 0, scorePair{})
}

func planScores(rows []int, p Plan) scorePair {
	var out scorePair
	prev := 0
	for _, v := range p.Visits {
		curr := rows[v.Row]
		if v.Start {
			prev = 0
			out.loop += int64(ARMStart(bits.OnesCount(uint(curr))))
		} else {
			out.loop += int64(ARMChange(bits.OnesCount(uint(prev&^curr)), bits.OnesCount(uint(curr&^prev))))
		}
		out.refs += int64(bits.OnesCount(uint(prev ^ curr)))
		prev = curr
	}
	return out
}

func TestARMFourRowConflict(t *testing.T) {
	// Columns 0..9 have distinct supports. Optima require either a
	// three-edge path or a single edge and two independent starts.
	v := []int{0b1101101101, 0b1010110110, 0b1100111000, 0b1111000000}
	count := 0
	found := map[scorePair]bool{}
	eachSchedule(v, func(s scorePair) {
		count++
		if s.refs < 18 || s.loop < 204 || s.refs == 18 && s.loop < 213 {
			t.Fatal(s)
		}
		found[s] = true
	})
	if count != 192 || !found[scorePair{18, 213}] || !found[scorePair{19, 204}] {
		t.Fatal(count, found)
	}
	g := Build(maskRows(v))
	if _, ok := g.BalancedExact(3); ok {
		t.Fatal("oversized component accepted")
	}
	p, ok := g.BalancedExact(4)
	if !ok || planScores(v, p) != (scorePair{18, 213}) {
		t.Fatal("wrong balance", p)
	}
}

func TestARMBalanced(t *testing.T) {
	r := rand.New(rand.NewPCG(13, 11))
	for it := range 400 {
		n := 1 + r.IntN(6)
		v := make([]int, n)
		for i := range v {
			v[i] = r.IntN(1 << (3 + it%6))
		}
		ref, loop, joint := int64(1<<60), int64(1<<60), int64(1<<60)
		eachSchedule(v, func(s scorePair) {
			ref, loop, joint = min(ref, s.refs), min(loop, s.loop), min(joint, s.combined())
		})
		g := Build(maskRows(v))
		p, ok := g.BalancedExact(6)
		if !ok {
			t.Fatal(v)
		}
		costOf(t, v, p)
		got := planScores(v, p)
		if got.combined() != joint || 11*got.refs > 13*ref || 11*got.loop > 13*loop {
			t.Fatal(v, got, ref, loop, joint)
		}
	}
}
