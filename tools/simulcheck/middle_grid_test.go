package main

import (
	"slices"
	"testing"
)

// Uniform sufficient conditions on all right columns. No actual
// cancellation in the prepared column, output or check is assumed.
type middlePair struct {
	p, q    int
	choices []int
}

func (v middlePair) volume() int  { return v.p * v.q }
func (v middlePair) maxSpan() int { return v.p - 1 + (v.q-1)*slices.Max(v.choices) }

func middleGrid(s int) []middlePair {
	pairs := map[[2]int]map[int]bool{}
	for b := 128; b <= 511; b++ {
		for c := 128; c <= 511; c++ {
			if s*(1+b+b*c) > (1<<24)-512 {
				break
			}
			r, y := (middleStep{b: b, c: c}).bounds()
			p := 1 + (s+r)/b
			q := 1 + (s+y+p-1)/c
			key := [2]int{p, q}
			if pairs[key] == nil {
				pairs[key] = map[int]bool{}
			}
			pairs[key][c] = true
		}
	}
	var values []middlePair
	for k, seps := range pairs {
		v := middlePair{p: k[0], q: k[1]}
		for c := range seps {
			v.choices = append(v.choices, c)
		}
		slices.Sort(v.choices)
		values = append(values, v)
	}
	slices.SortFunc(values, func(a, b middlePair) int {
		if a.volume() == b.volume() {
			return a.p - b.p
		}
		return a.volume() - b.volume()
	})
	return values
}

func TestMiddleBoxCapacity(t *testing.T) {
	for _, tc := range []struct{ s, k, g, minPair, width int }{
		{380, 512, 9, 6, 22648951},
		{545, 768, 6, 15, 20347564},
		{782, 1024, 4, 36, 18536257},
		{853, 1152, 4, 49, 18310909},
	} {
		options := middleGrid(tc.s)
		u := 0
		for _, v := range options {
			u = max(u, v.maxSpan())
		}
		span := 1 + ((1<<24)/tc.s)*u
		if options[0].volume() != tc.minPair || span != tc.width {
			t.Fatal(tc, span, options[0])
		}
		n := 1
		for range tc.g {
			n *= tc.minPair
		}
		if n > span || n*tc.minPair <= span {
			t.Fatal(tc, n)
		}
		// The supplied construction must pass every uniform cap.
		g := middleLength(tc.k)
		steps := middleChoice(tc.k, g)
		if tc.s == 380 {
			steps = middleNine()
			g = len(steps)
		}
		if g != tc.g {
			t.Fatal("bound not attained", tc, g)
		}
		check := 0
		for _, d := range steps[:g] {
			x, y := d.limits()
			if min(x, y) < tc.s || tc.s*(1+d.b+d.b*d.c) > (1<<24)-512 {
				t.Fatal(tc, d, x, y)
			}
			check += d.beta * tc.s
		}
		if check > 1<<24 {
			t.Fatal(tc, check)
		}
		t.Log("support", tc.s, "bound", tc.g, "construction", g)
	}
}

// Enumerate multiplicities without enumerating permutations. A valid
// weighting must fit the full box, even using the largest admissible
// coefficient span amongst the pairs actually present.
func middleLists(v []middlePair, terms, cap int, visit func([8]uint8)) {
	maxWidth := 0
	for _, z := range v {
		maxWidth = max(maxWidth, z.maxSpan())
	}
	var rec func([8]uint8, int, int, int, int)
	rec = func(cnt [8]uint8, i, left, n, wide int) {
		if n > 1+maxWidth*cap {
			return
		}
		if left == 0 {
			if n <= 1+wide*cap {
				visit(cnt)
			}
			return
		}
		for j := i; j < len(v); j++ {
			cnt[j]++
			rec(cnt, j, left-1, n*v[j].volume(), max(wide, v[j].maxSpan()))
			cnt[j]--
		}
	}
	rec([8]uint8{}, 0, terms, 1, 0)
}

type middleState struct {
	prefix  int
	count   [8]uint8
	pending [9]uint32 // (prefix of a placed q) * 8 + pair index
}

func middleGCD(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// If a q position has place value D, its coefficient beta*c must
// be D times a unit mod q. A matched p at L <= D also requires
// beta/L to be an integer coprime to p. For an unpaired q use L=1
// without that last condition to obtain a lower bound.
func (v middlePair) minUnit(ratio int, paired bool) int {
	best := 0
	for _, c := range v.choices {
		d := middleGCD(c, ratio)
		u, w := ratio/d, c/d
		if middleGCD(w, v.q) != 1 || paired && middleGCD(u, v.p) != 1 {
			continue
		}
		if best == 0 || u < best {
			best = u
		}
	}
	return best
}

// Scan the place values backwards. Only the still open q positions
// and the multiplicities of unused pairs affect the next transition.
// The sum of completed weights is the cost to reach this state.
func canMatchMiddle(v []middlePair, counts [8]uint8, cap int) (bool, int) {
	init := middleState{prefix: 1, count: counts}
	for i, n := range counts {
		for range n {
			init.prefix *= v[i].volume()
		}
	}
	seen := make(map[middleState]int)
	type key struct {
		pair, ratio int
		paired      bool
	}
	memo := make(map[key]int)
	unit := func(i, ratio int, paired bool) int {
		k := key{i, ratio, paired}
		if x, ok := memo[k]; ok {
			return x
		}
		x := v[i].minUnit(ratio, paired)
		memo[k] = x
		return x
	}
	var rec func(middleState, int, int, int) bool
	rec = func(s middleState, used, lower, n int) bool {
		if used+lower > cap {
			return false
		}
		if s.prefix == 1 {
			return true
		}
		if z, ok := seen[s]; ok && z <= used {
			return false
		}
		seen[s] = used
		for j, code := range s.pending[:n] {
			i, d := int(code&7), int(code>>3)
			left := s.prefix / v[i].p
			if left > cap-used {
				continue
			}
			u := unit(i, d/left, true)
			if u == 0 {
				continue
			}
			t := s
			t.prefix = left
			copy(t.pending[j:], s.pending[j+1:n])
			t.pending[n-1] = 0
			if rec(t, used+left*u, lower-unit(i, d, false), n-1) {
				return true
			}
		}
		for i, num := range s.count {
			if num == 0 {
				continue
			}
			d := s.prefix / v[i].q
			estimate := unit(i, d, false)
			if estimate == 0 {
				continue
			}
			t := s
			t.prefix = d
			t.count[i]--
			t.pending[n] = uint32(d*8 + i)
			if rec(t, used, lower+estimate, n+1) {
				return true
			}
		}
		return false
	}
	ok := rec(init, 0, 0, 0)
	return ok, len(seen)
}

func TestMiddleMatchedPositions(t *testing.T) {
	const s, cap = 380, (1 << 24) / 380
	v := middleGrid(s)
	if len(v) != 8 {
		t.Fatal(v)
	}
	// Validate the search on a known eight-pair construction.
	var known [8]uint8
	for i, e := range v {
		if e.p*e.q == 8 {
			known[i] = 4
		}
	}
	if ok, _ := canMatchMiddle(v, known, 43605); !ok {
		t.Fatal("missed eight")
	}
	count, states := 0, 0
	middleLists(v, 9, cap, func(s [8]uint8) {
		count++
		ok, n := canMatchMiddle(v, s, cap)
		states += n
		if ok {
			t.Fatal("admissible nine", s)
		}
	})
	if count != 87 {
		t.Fatal(count)
	}
	t.Log("multiplicity patterns", count, "distinct states", states)
}
