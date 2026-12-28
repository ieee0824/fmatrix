//go:build ignore

// Count the largest subset of five trits reconstructed by a single
// affine map on five fixed low-byte projections. Run this file alone.
package main

import (
	"fmt"
	"math/bits"
	"sort"
)

const (
	trits  = 243
	needed = 220
	lost   = trits - needed
)

type row [5]int
type labels [4]uint64

func (v *labels) add(i int) { v[i>>6] |= 1 << uint(i&63) }
func (v labels) count() int {
	return bits.OnesCount64(v[0]) + bits.OnesCount64(v[1]) + bits.OnesCount64(v[2]) + bits.OnesCount64(v[3])
}

func expect(q bool, msg string) {
	if !q {
		panic(msg)
	}
}

func dot(d, t row) int {
	s := 0
	for j, x := range t {
		s += x * d[j]
	}
	return s
}

func point(i int) (t row) {
	for j := range t {
		t[j] = i%3 - 1
		i /= 3
	}
	return
}

// For each distinct lower endpoint of a feasible closed interval,
// record exactly the point labels left out. The pre-test only sorts
// the values. Point identities matter during the subsequent union.
func intervals(d row) []labels {
	var values [trits]int
	for i := range values {
		values[i] = dot(d, point(i))
	}
	ordered := values
	sort.Ints(ordered[:])
	var bad []labels
	for j := 0; j <= lost; j++ {
		start := ordered[j]
		if (j > 0 && ordered[j-1] == start) || ordered[j+needed-1] > start+255 {
			continue
		}
		var miss labels
		for i, v := range values {
			if v < start || v > start+255 {
				miss.add(i)
			}
		}
		expect(miss.count() <= lost, "interval mismatch")
		bad = append(bad, miss)
	}
	return bad
}

// Keep the row for multiplier 1. For every other multiplier it is
// enough to visit 2..127, up to negation. Rows may be dependent,
// which can only add candidates to this necessary condition.
type tally struct {
	width                         [6]int
	accepted, contenders, windows int
	kept                          [5]int
}

func (c *tally) together(lines [][]labels, start, depth int, prior labels) {
	last := len(lines) - (5 - depth)
	if depth == 0 {
		last = 0
	}
	for i := start; i <= last; i++ {
		for _, w := range lines[i] {
			c.windows++
			union := prior
			for j := range union {
				union[j] |= w[j]
			}
			if union.count() > lost {
				continue
			}
			c.kept[depth]++
			if depth == 4 {
				panic("found five rows on the same 220 labels")
			}
			c.together(lines, i+1, depth+1, union)
		}
	}
}

func (c *tally) inspect(d row) {
	first := intervals(d)
	if len(first) == 0 {
		return
	}
	c.accepted++
	lines := [][]labels{first}
	for a := 2; a <= 127; a++ {
		var w row
		ok := true
		for j, v := range d {
			w[j] = int(int8(a * v))
			if w[j] == -128 {
				ok = false
				break
			}
		}
		if ok {
			if ws := intervals(w); len(ws) > 0 {
				lines = append(lines, ws)
			}
		}
	}
	if len(lines) < 5 {
		return
	}
	c.contenders++
	c.together(lines, 0, 0, labels{})
}

// Prefix coefficients are positive and strictly increasing. Rotating
// a 256-bit set by ±s appends one trit to all reachable byte sums.
func shift(s labels, d int) (r labels) {
	words, offset := (d&255)>>6, uint(d&63)
	for i, x := range s {
		r[(i+words)&3] |= x << offset
		r[(i+words+1)&3] |= x >> (64 - offset)
	}
	return
}

func (c *tally) prefix(candidates []int, r row, j int, used labels, weight int) {
	if j == 5 {
		c.inspect(r)
		return
	}
	for i, s := range candidates {
		if len(candidates)-i < 5-j {
			break
		}
		u, v := shift(used, s), shift(used, -s)
		for q := range u {
			u[q] |= v[q] | used[q]
		}
		if u.count()*(weight/3) < needed {
			continue
		}
		r[j] = s
		c.width[j+1]++
		c.prefix(candidates[i+1:], r, j+1, u, weight/3)
	}
}

// A square minor evaluated by signed expansion. Each product and
// the sum of at most 5! products fit in int64.
func det(g []row, used uint) int64 {
	if len(g) == 0 {
		return 1
	}
	var d int64
	sign := int64(1)
	for j, x := range g[0] {
		mask := uint(1) << j
		if used&mask != 0 {
			continue
		}
		d += sign * int64(x) * det(g[1:], used|mask)
		sign = -sign
	}
	return d
}

func witness() {
	g := []row{{1, 3, 9, 28, 86}, {3, 9, 27, 84, 2}, {9, 27, 81, -4, 6}, {27, 81, -13, -12, 18}, {83, -7, -21, 20, -30}}
	a := row{1, 3, 9, 27, 83}
	h := []row{{1, -1, 1, 0, 3}, {-1, 1, 0, 3, -1}, {0, 0, 3, -1, 0}, {0, 3, -1, 0, 0}, {3, -1, 0, 0, 0}}
	expect(det(g, 0) == 1<<32, "singular or changed example")
	var bytes labels
	var byWeight [6]int
	var correction [5]int
	attained := 0
	for i := range trits {
		t := point(i)
		x := dot(g[0], t)
		expect(x == int(int8(x)), "code")
		bytes.add(x & 255)
		var raw, carry row
		count, weight := 0, 0
		for j, w := range g {
			if t[j] != 0 {
				weight++
			}
			raw[j] = int(int8(x * a[j]))
			delta := dot(w, t) - raw[j]
			expect(delta == 0 || delta == 256 || delta == -256, "carry range")
			if delta != 0 {
				correction[j]++
				count++
			}
			carry[j] = delta / 256
		}
		expect(count <= 1, "overlapping exceptions")
		if count == 0 {
			attained++
		} else {
			byWeight[weight]++
		}
		for j, w := range h {
			expect(dot(w, raw)+256*dot(w, carry) == 256*t[j], "inverse")
		}
	}
	expect(bytes.count() == trits && attained == 219, "attainability")
	expect(byWeight == [6]int{0, 0, 0, 4, 14, 6} && correction == [5]int{0, 0, 0, 8, 16}, "exceptions")
	fmt.Println("attained", attained, "of", bytes.count(), "corrections", correction, "by weight", byWeight)
}

func main() {
	witness()
	var steps []int
	for d := 1; d <= 127; d++ {
		capacity := 0
		for a := 0; a < d; a++ {
			n := 1 + (255-a)/d
			capacity += n / 3
		}
		if capacity >= 81-lost {
			steps = append(steps, d)
		}
	}
	var c tally
	c.prefix(steps, row{}, 0, labels{1}, trits)
	fmt.Println("steps", len(steps), "prefixes", c.width[1:], "first fits", c.accepted, "at least five", c.contenders)
	fmt.Println("window tests", c.windows, "surviving prefixes", c.kept)
	expect(len(steps) == 91 && c.width[5] == 67910 && c.accepted == 11729 && c.contenders == 3570,
		"first-coordinate coverage")
	expect(c.windows == 7661212 && c.kept == [5]int{64646, 166242, 198447, 142031, 0},
		"joint coverage")
}
