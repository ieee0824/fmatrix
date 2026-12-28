//go:build ignore

// Run with go run tools/trit_chain_bound.go [-list].
// Finite checks for docs/TRIT_CHAIN_BOUND.md. Only integer operations.
package main

import (
	"flag"
	"fmt"
	"math/bits"
)

type vector [5]int

var (
	m    = vector{1, 3, 9, 27, 81}
	d1   = m
	d85  = vector{85, -1, -3, -9, -27}
	d86  = vector{86, 2, 6, 18, 54}
	d171 = vector{171, 1, 3, 9, 27}
)

const missing = 256 - 243

func require(b bool, reason string) {
	if !b {
		panic(reason)
	}
}

func s8(x int) int     { return int(int8(x)) }
func valid(x int) bool { return -128 <= x && x <= 127 }

func point(q int, z vector) (p vector) {
	for j, a := range m {
		p[j] = s8(a*q + z[j])
	}
	return
}

// All entry points use signed q=-128..127. Bias zero on coordinate 0
// makes its numerical value q. Array index i always stands for q=i-128.
func losses(last int, d vector) (maxima [4]int) {
	for j := 1; j < 5; j++ {
		for z := range 256 {
			lost := 0
			for q := -128; q <= last; q++ {
				if !valid(s8(m[j]*q+z) + d[j]) {
					lost++
				}
			}
			maxima[j-1] = max(maxima[j-1], lost)
		}
	}
	return
}

func geometry() {
	for i := range m {
		require(d1[i]+d85[i] == d86[i] && d85[i]+d86[i] == d171[i], "triangle")
		for _, d := range []vector{d1, d85, d86, d171} {
			require(s8(m[i]*d[0]) == s8(d[i]), "edge residue")
		}
	}
	require(losses(42, d85) == [4]int{1, 3, 9, 19}, "D85")
	require(losses(-44, d86) == [4]int{1, 3, 9, 19}, "second triangle")
	require(losses(-44, d171) == [4]int{1, 2, 5, 11}, "D171")
}

type mask [4]uint64

func (a *mask) set(i int) { a[i/64] |= 1 << uint(i%64) }
func (a mask) count() int {
	return bits.OnesCount64(a[0]) + bits.OnesCount64(a[1]) + bits.OnesCount64(a[2]) + bits.OnesCount64(a[3])
}
func (a mask) and(b mask) mask {
	return mask{a[0] & b[0], a[1] & b[1], a[2] & b[2], a[3] & b[3]}
}
func (a mask) or(b mask) mask {
	return mask{a[0] | b[0], a[1] | b[1], a[2] | b[2], a[3] | b[3]}
}

// For a possible third of a difference, certify that D itself occurs
// even after any 13 deletions. Each box has 16 consecutive biases on
// each of the four free coordinates. Intersect the valid start sets.
func commonStarts(d vector) int {
	var allowed [5][16]mask
	for j, a := range m {
		for group := range 16 {
			first, last := 16*group, 16*group+15
			if j == 0 {
				first, last = 0, 0
			}
			for i := range 256 {
				ok := true
				for z := first; z <= last; z++ {
					if !valid(s8(a*(i-128)+z) + d[j]) {
						ok = false
						break
					}
				}
				if ok {
					allowed[j][group].set(i)
				}
			}
		}
	}
	low := 256
	for _, a := range allowed[1] {
		for _, b := range allowed[2] {
			left := allowed[0][0].and(a).and(b)
			for _, c := range allowed[3] {
				for _, last := range allowed[4] {
					low = min(low, left.and(c).and(last).count())
				}
			}
		}
	}
	return low
}

func thirds() (steps, low []int) {
	// Negate the difference to make its first component positive.
	for delta := 1; delta <= 85; delta++ {
		d := point(delta, vector{})
		ok := true
		for _, x := range d {
			if x < -85 || x > 85 {
				ok = false
			}
		}
		if !ok {
			continue
		}
		n := commonStarts(d)
		require(n > 2*missing, "a third could disappear")
		steps = append(steps, delta)
		low = append(low, n)
	}
	return
}

// A final independent check uses actual differences of signed vectors.
// No threshold masks or prefix labels from the pruning pass are reused.
type result struct {
	z                                  vector
	raw, forced, lower, exact, choices int
}

func audit(z vector) result {
	var groups [243][]int
	var f [256]vector
	for i := range f {
		f[i] = point(i-128, z)
		key := 0
		for _, x := range f[i] {
			key = 3*key + (x+129)%3
		}
		groups[key] = append(groups[key], i)
	}
	var edges [][2]int
	var endpoint, selected [256]bool
	for i, p := range f {
		for j, q := range f {
			var diff vector
			for h := range diff {
				diff[h] = q[h] - p[h]
			}
			if diff == d171 {
				require(!endpoint[i] && !endpoint[j], "D171 must be a matching")
				endpoint[i], endpoint[j] = true, true
				edges = append(edges, [2]int{i, j})
			}
		}
	}
	out := result{z: z, raw: len(edges), lower: len(edges), exact: 256}
	var variable [][]int
	for _, g := range groups {
		require(len(g) > 0, "missing residue in audit")
		if len(g) == 1 {
			selected[g[0]] = true
			continue
		}
		variable = append(variable, g)
		touched := 0
		for _, i := range g {
			if endpoint[i] {
				touched++
			}
		}
		out.lower -= min(len(g)-1, touched)
	}
	count := func() int {
		n := 0
		for _, e := range edges {
			if selected[e[0]] && selected[e[1]] {
				n++
			}
		}
		return n
	}
	out.forced = count()
	var visit func(int)
	visit = func(j int) {
		if j == len(variable) {
			out.choices++
			out.exact = min(out.exact, count())
			return
		}
		for _, x := range variable[j] {
			selected[x] = true
			visit(j + 1)
			selected[x] = false
		}
	}
	visit(0)
	require(out.forced > 54 && out.forced <= out.lower && out.lower <= out.exact, "D171 bound failed")
	return out
}

type labels [256]uint8

// At least three points must realize each four-coordinate residue.
// Each of those points can supply just one final coordinate.
func prefix(key *labels, a, b, c, d *labels) bool {
	var counts [81]int
	for i := range key {
		k := 27*a[i] + 9*b[i] + 3*c[i] + d[i]
		key[i] = k
		counts[k]++
	}
	for _, n := range counts {
		if n < 3 {
			return false
		}
	}
	return true
}

func covers(key, last *labels) bool {
	var seen [243]bool
	repeats := 0
	for i, x := range key {
		k := 3*x + last[i]
		if seen[k] {
			repeats++
			if repeats > missing {
				return false
			}
		}
		seen[k] = true
	}
	return true
}

type report struct {
	prefixes        [2]int
	tried, possible int
	final           []result
}

func search() (r report) {
	// A D171 edge starts at q=-128..-44. A bit marks a start
	// disallowed at this coordinate for this particular bias.
	var bad [5][256]mask
	var residue [5][256]labels
	for j, a := range m {
		for z := range 256 {
			for i := range 256 {
				x := s8(a*(i-128) + z)
				residue[j][z][i] = uint8((x + 129) % 3)
				if i < 85 && !valid(x+d171[j]) {
					bad[j][z].set(i)
				}
			}
		}
	}
	// 85 starts, at most 54 retained, at most 13 removed by unused
	// bytes. Thus 18 or more starts must be lost to coordinate wrap.
	// The per-coordinate maxima are 1,2,5,11 (checked above).
	for a := range 256 {
		for b := range 256 {
			ab := bad[1][a].or(bad[2][b])
			if ab.count()+5+11 < 18 {
				continue
			}
			for c := range 256 {
				abc := ab.or(bad[3][c])
				n := abc.count()
				if n+11 < 18 {
					continue
				}
				var key labels
				if !prefix(&key, &residue[0][0], &residue[1][a], &residue[2][b], &residue[3][c]) {
					continue
				}
				r.prefixes[n-7]++
				for d := range 256 {
					last := bad[4][d]
					if n+last.count() < 18 {
						continue
					}
					r.tried++
					if abc.or(last).count() < 18 {
						continue
					}
					r.possible++
					if !covers(&key, &residue[4][d]) {
						continue
					}
					r.final = append(r.final, audit(vector{0, a, b, c, d}))
				}
			}
		}
	}
	return
}

func main() {
	list := flag.Bool("list", false, "print remaining biases and independent checks as CSV")
	flag.Parse()
	geometry()
	steps, low := thirds()
	r := search()
	require(len(steps) == 19 && r.prefixes == [2]int{83188, 13776} && r.tried == 2198364 &&
		r.possible == 1482214 && len(r.final) == 30, "unexpected enumeration counts")
	if *list {
		fmt.Println("z0,z1,z2,z3,z4,raw,forced,lower,exact,choices")
	}
	var forced, lower, exact [86]int
	choices := 0
	for _, v := range r.final {
		require(v.raw == 67 && v.choices == 8192 && v.lower == v.exact, "unexpected final candidate")
		choices += v.choices
		forced[v.forced]++
		lower[v.lower]++
		exact[v.exact]++
		if *list {
			for _, z := range v.z {
				fmt.Printf("%d,", z)
			}
			fmt.Printf("%d,%d,%d,%d,%d\n", v.raw, v.forced, v.lower, v.exact, v.choices)
		}
	}
	require(forced == [86]int{59: 2, 60: 10, 61: 14, 62: 4} &&
		exact == [86]int{60: 8, 61: 18, 62: 4}, "unexpected D171 histogram")
	if *list {
		return
	}
	fmt.Println("maximum losses D85, second triangle, D171:", losses(42, d85), losses(-44, d86), losses(-44, d171))
	fmt.Println("possible thirds (first coordinate):", steps)
	fmt.Println("minimum common starts over 16^4 boxes:", low)
	fmt.Println("prefixes with 7/8 losses:", r.prefixes)
	fmt.Println("sum / union / all residues:", r.tried, r.possible, len(r.final))
	fmt.Println("D171 edges: forced lower exact (case counts)")
	for n := range forced {
		if forced[n]+lower[n]+exact[n] > 0 {
			fmt.Println(n, forced[n], lower[n], exact[n])
		}
	}
	fmt.Println("representative selections checked:", choices)
	fmt.Println("D171: all candidates exceed 54")
}
