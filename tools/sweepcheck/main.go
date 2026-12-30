// Standalone combinatorial reference for the Johnson sweeps.
// go run ./tools/sweepcheck > build/sweep-counts.csv
//
// No kernel calls, timing or external data.  Count each binary addition or
// subtraction once. Copies, sign and permutation are free. Evaluate products
// modulo 2^64, but compare mathematical direction classes before scaling.
package main

import (
	"encoding/csv"
	"fmt"
	"math/bits"
	"os"
	"strconv"
	"strings"
)

type shape struct {
	k, r, d int // d == 0 selects all nonzero ternary profiles modulo sign.
}

func check(ok bool, msg string, args ...any) {
	if !ok {
		panic(fmt.Sprintf(msg, args...))
	}
}

func choose(n, j int) int64 {
	if j < 0 || j > n {
		return 0
	}
	v := int64(1)
	for i := 1; i <= j; i++ {
		v = v * int64(n-i+1) / int64(i)
	}
	return v
}

func pow3(n int) int {
	v := 1
	for i := 0; i < n; i++ {
		v *= 3
	}
	return v
}

func weight(x int) int { return bits.OnesCount(uint(x)) }

// Price a rank request without the colex recursion. At pivot z there are h
// selected points above z and t below it. An addition needs live values with
// and without z, hence z >= r-h and t < r-h. The result can reach precisely
// ranks t..t+h, since only the h larger selected points can still be removed.
type price struct{ down, up int64 }

func formula(k, r, mask int) price {
	if mask == 0 {
		return price{}
	}
	var a int64
	for h := 0; h < r; h++ {
		for z := r - h; z < k-h; z++ {
			hi := choose(k-1-z, h)
			for t := 0; t < r-h; t++ {
				if (mask>>t)&((2<<h)-1) != 0 {
					a += hi * choose(z, t)
				}
			}
		}
	}
	u := a - choose(k, r)
	for j := 0; j <= r; j++ {
		if mask&(1<<j) != 0 {
			u += choose(k, j)
		}
	}
	return price{a, u}
}

// Independent, explicit Boolean-lattice DAG. The first m nodes are
// independent inputs. An empty destination becomes an alias, not a gate.
type gate struct{ a, b int }
type dag struct {
	k, r  int
	sets  []int
	slot  []int
	nodes []gate
	refs  []int
}

func graph(k, r int) *dag {
	g := &dag{k: k, r: r, slot: make([]int, 1<<k)}
	for x := range g.slot {
		g.slot[x] = -1
		if weight(x) == r {
			g.slot[x] = len(g.sets)
			g.sets = append(g.sets, x)
		}
	}
	g.nodes = make([]gate, len(g.sets))
	for b := 1; b < len(g.slot); b <<= 1 {
		for x := range g.slot {
			if x&b != 0 || g.slot[x|b] < 0 {
				continue
			}
			src, dst := g.slot[x|b], g.slot[x]
			if dst < 0 {
				g.slot[x] = src
			} else {
				g.slot[x] = len(g.nodes)
				g.nodes = append(g.nodes, gate{dst, src})
			}
		}
	}
	g.refs = make([]int, len(g.nodes))
	check(int64(len(g.sets)) == choose(k, r), "bad input count k=%d r=%d", k, r)
	return g
}

// Count transposed additions at the node that receives each fan-in.
// This deliberately does not use the forward-to-reverse price identity.
func (g *dag) census(mask int) price {
	for i := range g.refs {
		g.refs[i] = 0
	}
	for x, id := range g.slot {
		if id >= 0 && mask&(1<<weight(x)) != 0 {
			g.refs[id]++
		}
	}
	var p price
	for i := len(g.nodes) - 1; i >= 0; i-- {
		if g.refs[i] == 0 {
			if i < len(g.sets) && mask != 0 {
				panic("unreachable source")
			}
			continue
		}
		p.up += int64(g.refs[i] - 1)
		if i >= len(g.sets) {
			op := g.nodes[i]
			g.refs[op.a]++
			g.refs[op.b]++
			p.down++
		}
	}
	want := formula(g.k, g.r, mask)
	check(p == want, "k=%d r=%d ranks=%b: DAG %+v formula %+v", g.k, g.r, mask, p, want)
	return p
}

// Least significant trit is the first coefficient. 0,1,2 encode 0,+1,-1.
// Parent indices are strictly smaller, so numeric order is a topological sort.
type profile struct {
	code, parent, last, sign int
	nz, suffix, rankMask     int
	f                        []int64
}

type family struct {
	shape
	words int
	list  []profile
}

func profiles(s shape) family {
	n := s.d
	if n == 0 {
		n = s.r + 1
	}
	fam := family{shape: s, words: pow3(n)}
	for code := 0; code < fam.words; code++ {
		p := profile{code: code, last: -1, suffix: -1, f: make([]int64, s.r+1)}
		if s.d > 0 {
			for t := range p.f {
				p.f[t] = 1
			}
			p.f[s.r]++
		}
		first := 0
		for j, place := 0, 1; j < n; j, place = j+1, place*3 {
			digit := (code / place) % 3
			if digit == 0 {
				continue
			}
			sign := 1
			if digit == 2 {
				sign = -1
			}
			if first == 0 {
				first = sign
			}
			p.parent, p.last, p.sign = code-digit*place, j, sign
			p.nz++
			if s.d > 0 {
				p.rankMask |= 1 << (j + 1)
				for t := range p.f {
					p.f[t] += int64(sign) * choose(t, j+1)
				}
			} else {
				p.f[j] = int64(sign)
			}
		}
		if s.d == 0 {
			if first != 1 {
				continue
			}
			// A suffix of +1s is already present during Pascal inversion.
			start := n - p.nz
			if code == (pow3(n)-pow3(start))/2 {
				p.suffix = start
			}
		}
		fam.list = append(fam.list, p)
	}
	want := fam.words
	if s.d == 0 {
		want = (want - 1) / 2
	}
	check(len(fam.list) == want, "profile enumeration %+v", s)
	return fam
}

type operations struct{ inverse, assemble int64 }

// Execute the final directed additions on a row of moments. No coefficient
// multiplications are used. The old variant can only reuse the total sum.
func (f family) execute(mom []int64, improved bool) ([]int64, operations) {
	var op operations
	a := append([]int64(nil), mom...)
	suffix := make([]int64, f.r+1)
	if f.d == 0 {
		for pass := 0; pass < f.r; pass++ {
			suffix[pass] = a[pass]
			for j := f.r - 1; j >= pass; j-- {
				a[j] -= a[j+1]
				op.inverse++
			}
		}
	}
	out := make([]int64, f.words)
	ready := make([]bool, f.words)
	for _, p := range f.list {
		switch {
		case f.d > 0 && p.code == 0:
			out[0] = a[0] + a[f.r]
			op.assemble++
		case f.d == 0 && p.nz == 1:
			out[p.code] = a[p.last]
		case f.d == 0 && (p.suffix == 0 || (improved && p.suffix > 0)):
			out[p.code] = suffix[p.suffix]
		default:
			if !ready[p.parent] {
				panic("unavailable parent")
			}
			j := p.last
			if f.d != 0 {
				j++
			}
			x, y := out[p.parent], a[j]
			if p.sign > 0 {
				out[p.code] = x + y
			} else {
				out[p.code] = x - y
			}
			op.assemble++
		}
		ready[p.code] = true
	}
	return out, op
}

// Testing these r+1 elementary histograms proves the entire row program by
// linearity, including all profiles at the larger, non-dense test sizes.
func (f family) formal() (operations, operations) {
	var old, next operations
	for t := 0; t <= f.r; t++ {
		mom := make([]int64, f.r+1)
		for j := range mom {
			mom[j] = choose(t, j)
		}
		a, x := f.execute(mom, false)
		b, y := f.execute(mom, true)
		for _, p := range f.list {
			if a[p.code] != p.f[t] || b[p.code] != p.f[t] {
				panic(fmt.Sprintf("formal failure %+v code=%d t=%d", f.shape, p.code, t))
			}
		}
		if t > 0 && (x != old || y != next) {
			panic("input-dependent operation count")
		}
		old, next = x, y
	}
	return old, next
}

// x and the complementary row are paired only at k=2r in the ternary
// family. Reverse the requested profile and restore its canonical sign.
func reflected(v []int64) (int, int64) {
	code, place := 0, 1
	var sign int64
	for j := len(v) - 1; j >= 0; j-- {
		if v[j] != 0 {
			if sign == 0 {
				sign = v[j]
			}
			if sign == v[j] {
				code += place
			} else {
				code += 2 * place
			}
		}
		place *= 3
	}
	return code, sign
}

// Small full oracle. Enumerate all incidences directly, without using the
// counting DAG, to form the moments. Compare every profile at every output
// against the dense matrix; also count primitive signed coefficient vectors
// by exact byte-string equality. This is not a probabilistic fingerprint.
func (f family) dense(sets []int, directions, minSupport int64) int64 {
	if f.k > 11 {
		return 0
	}
	m := len(sets)
	u := make([]int64, m)
	for i := range u {
		z := uint64(i+1) * 0x9e3779b97f4a7c15
		u[i] = int64(z ^ (z >> 23))
	}
	u[0] = -1 << 63
	u[m-1] = (1 << 63) - 1
	sum := make([]int64, 1<<f.k)
	for i, y := range sets {
		for z := y; ; z = (z - 1) & y {
			sum[z] += u[i]
			if z == 0 {
				break
			}
		}
	}
	classes := make(map[string]struct{})
	smallest := m + 1
	full := (1 << f.k) - 1
	var cells int64
	for _, x := range sets {
		rep := x
		if f.d == 0 && f.k == 2*f.r && (full^x) < x {
			rep = full ^ x
		}
		mom := make([]int64, f.r+1)
		for z := rep; ; z = (z - 1) & rep {
			mom[weight(z)] += sum[z]
			if z == 0 {
				break
			}
		}
		out, _ := f.execute(mom, true)
		for _, p := range f.list {
			got := out[p.code]
			if rep != x {
				code, sign := reflected(p.f)
				got = sign * out[code]
			}
			var want, sign int64
			nz := 0
			unit := false
			key := make([]byte, m)
			for i, y := range sets {
				a := p.f[weight(x&y)]
				want += a * u[i]
				if a != 0 {
					nz++
					if a == 1 || a == -1 {
						unit = true
					}
					if sign == 0 {
						sign = 1
						if a < 0 {
							sign = -1
						}
					}
				}
				if a < -127 || a > 127 {
					panic("small oracle needs a wider direction encoding")
				}
				key[i] = byte(a*sign + 128)
			}
			cells += int64(m)
			if got != want || !unit {
				panic(fmt.Sprintf("dense failure %+v x=%d code=%d got=%d want=%d", f.shape, x, p.code, got, want))
			}
			if nz > 1 {
				classes[string(key)] = struct{}{}
				if nz < smallest {
					smallest = nz
				}
			}
		}
	}
	check(int64(len(classes)) == directions && int64(smallest) == minSupport,
		"dense directions %+v got=%d,%d want=%d,%d", f.shape, len(classes), smallest, directions, minSupport)
	return cells
}

func (f family) lower(m, rows, p int64) (int64, int64, string) {
	b := m * p
	if f.d == 0 {
		b = rows*(p-2) + 1 // all-ones direction once, identity free
		if f.k == 2*f.r {
			b -= rows // complement is also an input direction
		}
	}
	minimum := m + 1
	var witness []int64
	for _, q := range f.list {
		var support int64
		for t, value := range q.f {
			if value != 0 {
				support += choose(f.r, t) * choose(f.k-f.r, f.r-t)
			}
		}
		if support > 1 && support < minimum {
			minimum, witness = support, q.f
		}
	}
	check(witness != nil, "no non-input direction %+v", f.shape)
	words := make([]string, len(witness))
	for i, v := range witness {
		words[i] = decimal(v)
	}
	return b, minimum, strings.Join(words, ":")
}

func decimal(x int64) string { return strconv.FormatInt(x, 10) }

var header = []string{
	"family", "k", "r", "d", "m", "profiles", "assembly_rows",
	"down", "up", "inverse", "assemble_old", "assemble_new", "total_old", "total_new",
	"directed_down", "directed_up", "directed_inverse", "directed_assemble_old",
	"directed_assemble_new", "directed_old", "directed_new",
	"direction_lower", "min_support", "support_lower", "support_witness",
	"independent_assembly_total", "cube_shared_down_total", "cube_paired_total",
	"dense_cells",
}

func (s shape) record() []string {
	check(s.r >= 1 && s.k >= 2*s.r && s.d >= 0 && s.d < s.r &&
		(s.d == 0 || s.k > 2*s.r), "unsupported shape %+v", s)
	f := profiles(s)
	g := graph(s.k, s.r)
	m := choose(s.k, s.r)
	p := int64(len(f.list))
	rows := m
	name := "cube"
	last := s.d
	if s.d == 0 {
		name, last = "ternary", s.r
		if s.k == 2*s.r {
			rows = m / 2
		}
	}
	mask := (2 << last) - 1
	down := formula(s.k, s.r, mask).down
	dDown := g.census(mask).down
	var up, dUp int64
	for j := 0; j <= last; j++ {
		up += formula(s.k, s.r, 1<<j).up
		dUp += g.census(1 << j).up
	}
	if s.k <= 9 {
		for i := 0; i < (2 << s.r); i++ {
			g.census(i)
		}
	}

	var inverse, independent int64
	assemblyOld, assemblyNew := m*p, m*p
	sharedText, pairText := "", ""
	if s.d == 0 {
		// Conservative central model: invert every row, assemble only
		// representatives. No extra cross-row suffix/prefix sharing.
		inverse = m * int64(s.r*(s.r+1)/2)
		assemblyOld = rows * (p - int64(s.r) - 2)
		assemblyNew = rows * (p - int64(2*s.r) - 1)
		for _, q := range f.list {
			if q.suffix != 0 { // the total T is already available
				independent += rows * int64(q.nz-1)
			}
		}
	} else {
		independent = m * (1 + int64(2*s.d)*p/3)
		shared, paired := down, down+m
		for _, q := range f.list {
			a := formula(s.k, s.r, q.rankMask|1|(1<<s.r)).up
			shared += a
			if q.sign > 0 { // one member of each nonzero +/- pair
				cost := formula(s.k, s.r, q.rankMask).up + 2*m
				if 2*a < cost {
					cost = 2 * a
				}
				paired += cost
			}
		}
		sharedText, pairText = decimal(shared), decimal(paired)
	}
	old, next := f.formal()
	dInv, dOld, dNew := m*old.inverse, rows*old.assemble, rows*next.assemble
	check(old.inverse == next.inverse && dInv == inverse &&
		dOld == assemblyOld && dNew == assemblyNew, "assembly discrepancy %+v", s)
	base := down + up + inverse
	dBase := dDown + dUp + dInv
	totalOld, totalNew := base+assemblyOld, base+assemblyNew
	b, minSupport, witness := f.lower(m, rows, p)
	lower := b + minSupport - 2
	check(dBase+dOld == totalOld && dBase+dNew == totalNew &&
		lower <= totalNew && totalNew <= totalOld, "total or lower discrepancy %+v", s)
	cells := f.dense(g.sets, b, minSupport)
	if s.k == 16 && s.r == 6 && s.d == 4 {
		check(totalNew == 835573 && b == 648648 && lower == 648917 &&
			sharedText == "4545631" && pairText == "2624811", "81-profile regression")
	}
	if s.k == 16 && s.r == 6 && s.d == 0 {
		check(totalOld == 9091820 && totalNew == 9051780 &&
			b == 8736729 && lower == 8736787, "ternary regression")
	}
	row := []string{name, strconv.Itoa(s.k), strconv.Itoa(s.r), strconv.Itoa(s.d)}
	for _, v := range []int64{
		m, p, rows, down, up, inverse, assemblyOld, assemblyNew, totalOld, totalNew,
		dDown, dUp, dInv, dOld, dNew, dBase + dOld, dBase + dNew, b, minSupport, lower,
	} {
		row = append(row, decimal(v))
	}
	row = append(row, witness, decimal(base+independent), sharedText, pairText, decimal(cells))
	check(len(row) == len(header), "CSV arity %+v", s)
	return row
}

func main() {
	// No stdout until all arithmetic, incidence, and direction checks pass.
	table := [][]string{header}
	for _, s := range []shape{
		{5, 2, 1}, {7, 3, 2}, {9, 4, 3}, {11, 5, 4},
		{14, 5, 3}, {16, 6, 3}, {16, 6, 4}, {16, 7, 5}, {18, 8, 4},
		{2, 1, 0}, {3, 1, 0}, {4, 2, 0}, {5, 2, 0},
		{6, 3, 0}, {7, 3, 0}, {8, 4, 0}, {10, 4, 0},
		{14, 5, 0}, {16, 6, 0}, {16, 7, 0},
	} {
		table = append(table, s.record())
	}
	if err := csv.NewWriter(os.Stdout).WriteAll(table); err != nil {
		panic(err)
	}
}
