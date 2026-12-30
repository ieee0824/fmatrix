// Standalone oracle for the level-marked center witness. Standard library only.
//
//	go run ./tools/centercheck/levels [-trace]
//	go run ./tools/centercheck -json | go run ./tools/centercheck/levels -stdin
//
// The second form accepts successive Example objects, optionally with Answer.
// Larger cases are reported as skipped, never truncated. No timings are taken.
//
// All residual subsets are visited, including private and already closed ones
// for the potential. This intentionally avoids the fast marginal-sums method.
// Labels can use any 8 of the 64 original bits, and there may be at most 65536
// physical labels total. Offsets include the original centers, even off support.
// The order is built from the END, choosing the least original bit with score
// <= 0. Order lists the active bits in FORWARD order; OrderHex includes all 64.
// All fields ending in 256 are integers with an implicit denominator of 256.
// In particular P256 denotes the potential, not the input center P.
//
// Independent checks:
//   - every deletion charge directly from every subset containing that bit;
//   - min/max potential over all orders by subset DP;
//   - chosen payment against a second sum using the final maxima of subsets;
//   - exact symbolic coefficient of every F(t) at every distinct row/column;
//   - Answer, if supplied, using int64 wrap and the actual right-hand side.
//
// This oracle does not solve the minimum arithmetic-cost cut. ProjectedCost
// uses the prescribed marked witness after folding (offset,remaining mask).
// PhysicalCost charges that witness on the original labels without projection.
package main

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/bits"
	"os"
)

const (
	maxBits         = 8
	maxLabels       = 1 << 16
	scale     int64 = 256
	rootLevel       = 1 << 20
)

type Example struct {
	Name             string
	Rows, Cols       []uint64
	P, Q             uint64
	F, Input, Answer []int64
}

type Step struct {
	LastBit              int
	Charge256, Budget256 int64
	// Vectors use increasing original active-bit order, zero if already removed.
	C256, B256 []int64
}

type Mark struct {
	Mask, Parent                     uint64
	Rows, Cols                       int64
	J                                int
	K, Heavy16                       int64 // Heavy16 is the long-label mass times 16
	LongCount                        int64
	Drop, Reached, CommonTail, Close bool
}

type Report struct {
	Name                                                                string
	Skip                                                                string
	Rows, Cols                                                          int
	Active                                                              []int
	Order                                                               []int
	OrderHex                                                            string
	M                                                                   int64
	P256, Paid256, Budget256, Bound256, Min256, Max256                  int64
	Drops, Reached, Leaves, Marked, CloseZero, ClosePositive, CloseLeaf int
	ClosedMasks                                                         []uint64
	PhysicalCost, ProjectedCost                                         int64
	VerifiedCells                                                       int64
	AnswerChecked                                                       bool
	Selection                                                           []Step
	Nodes                                                               []Mark
}

type label struct {
	m, bias, u   int
	original     uint64
	count, input int64
	w16          []int64
}

type node struct {
	n               [2]int64
	j               int
	k, phi2         int64
	parent, tail    int
	reached, closed bool
}

type oracle struct {
	e      Example
	r      Report
	c      int
	all    int
	masks  []uint64
	labels [2][]label
	nodes  []node
	trace  bool
}

func require(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}

func pc(x int) int     { return bits.OnesCount(uint(x)) }
func pop(x uint64) int { return bits.OnesCount64(x) }
func index(e int) int  { return bits.TrailingZeros(uint(e)) }

func b(u int) int64 {
	z := int64(1)
	for z*z < int64(u+1) {
		z <<= 1
	}
	return z
}

func w(h int) int64        { return int64(h+1) << ((13*h + 15) / 16) }
func tau(p, q int64) int64 { return 2*p*q - p - q }

func (o *oracle) prepare() bool {
	e := &o.e
	o.r = Report{Name: e.Name, Rows: len(e.Rows), Cols: len(e.Cols), Active: []int{}, Order: []int{}, ClosedMasks: []uint64{}}
	if len(e.Rows) > maxLabels || len(e.Cols) > maxLabels-len(e.Rows) {
		o.r.Skip = "over 65536 physical labels"
		return false
	}
	if e.Input != nil {
		require(len(e.Input) == len(e.Cols), "Input length")
	}
	if e.Answer != nil {
		require(len(e.Answer) == len(e.Rows), "Answer length")
	}
	var support uint64
	for _, x := range e.Rows {
		support |= x ^ e.P
	}
	for _, y := range e.Cols {
		support |= y ^ e.Q
	}
	for z := support; z != 0; z &= z - 1 {
		o.r.Active = append(o.r.Active, bits.TrailingZeros64(z))
	}
	t := len(o.r.Active)
	if t > maxBits {
		o.r.Skip = "over 8 active residual bits"
		return false
	}
	o.c = pop(e.P & e.Q)
	o.all = (1 << t) - 1
	o.masks = make([]uint64, o.all+1)
	o.nodes = make([]node, o.all+1)
	local := make(map[uint64]int, o.all+1)
	for s := 0; s <= o.all; s++ {
		var z uint64
		for i, j := range o.r.Active {
			if s&(1<<i) != 0 {
				z |= uint64(1) << j
			}
		}
		o.masks[s] = z
		local[z] = s
	}
	for side, data := range [2][]uint64{e.Rows, e.Cols} {
		p, q := e.P, e.Q
		if side == 1 {
			p, q = q, p
		}
		// Compress repeated labels only for storage. All threshold counts,
		// weights, potential and budget contributions retain the multiplicity.
		counts := make([]int64, o.all+1)
		input := make([]int64, o.all+1)
		for i, x := range data {
			m := local[x^p]
			counts[m]++
			if side == 1 && e.Input != nil {
				input[m] += e.Input[i]
			}
		}
		A := func(z uint64) int { return pop(z&q) - 2*pop(z&p&q) }
		for m, n := range counts {
			if n == 0 {
				continue
			}
			value := o.masks[m] ^ p
			L := label{m: m, bias: pop(value&q) - o.c, u: pc(m), original: value, count: n, input: input[m], w16: make([]int64, o.all+1)}
			require(L.bias == A(o.masks[m]), "bias")
			b2 := b(L.u) * b(L.u)
			o.r.M += n << L.u
			for s, z := range o.masks {
				if s&^m != 0 {
					continue
				}
				o.nodes[s].n[side] += n
				d := int64(L.bias - 2*A(z))
				L.w16[s] = 16 + (16/b2)*d*d
				require(L.w16[s] >= 16 && L.w16[s] <= 80, "weight range")
			}
			o.labels[side] = append(o.labels[side], L)
		}
	}
	o.nodes[0].j = rootLevel
	for s := 1; s <= o.all; s++ {
		z := &o.nodes[s]
		z.k = b(pc(s))
		for z.k < z.n[0]+z.n[1] {
			z.j++
			z.k *= 2
		}
		require(z.j <= 15, "level range")
		z.phi2 = int64(2*(24-z.j%12)) >> (z.j / 12)
	}
	return true
}

type cost struct {
	c, budget [maxBits]int64
}

func choose(n, r int) int64 {
	x := int64(1)
	for j := 1; j <= r; j++ {
		x = x * int64(n-j+1) / int64(j)
	}
	return x
}

// At v remaining bits of one label, sum_e sum_{C containing e}
// (phi(C)-phi(C-e)) = sum_C (2|C|-v) phi(C).
// Since 0 <= phi <= 24, its upper bound is
// 24 * v * binomial(v-1,floor((v-1)/2)). Multiply by max W for this
// label before dividing by the power-of-two budget divisor. This small-u
// envelope is independent of order; it is not a proof for unbounded u.
func envelope(L label, v int) int64 {
	bu := b(L.u)
	maxW16 := int64(16) + int64(16*L.u*L.u)/(bu*bu)
	pairs := int64(v) * choose(v-1, (v-1)/2)
	return (scale / 16) * 24 * bu * w(L.u-v) * maxW16 * pairs / (int64(1) << (bits.Len(uint(v)) - 1))
}

// 16 W, 2 phi and a further factor of 8 give the common denominator
// 256 even after the division by 2^floor(log2(v)), which is at most 8.
// All intermediate totals fit int64. A single charge term before copies
// is <= 8*4*512*80*48. There are <=128 terms per bit and label,
// <=8 active bits, <=8 steps and <=65536 physical labels.
func (o *oracle) effects(S int) (z cost) {
	for _, family := range o.labels {
		for _, L := range family {
			U := S & L.m
			if U == 0 {
				continue
			}
			v := pc(U)
			var c [maxBits]int64
			factor := (scale / 32) * b(L.u) * w(L.u-v)
			// Intentionally independent of any marginal-sum calculation.
			for s := U; s != 0; s = (s - 1) & U {
				for a := s; a != 0; a &= a - 1 {
					e := a & -a
					d := o.nodes[s].phi2 - o.nodes[s^e].phi2
					require(d >= 0, "level not monotone")
					c[index(e)] += factor * L.w16[s] * d
				}
			}
			var sum int64
			for _, x := range c {
				sum += x
			}
			div := int64(1) << (bits.Len(uint(v)) - 1)
			require(sum%div == 0, "inexact per-label budget")
			fund := sum / div
			require(fund <= envelope(L, v), "per-label envelope")
			for a := U; a != 0; a &= a - 1 {
				i := index(a)
				z.c[i] += c[i] * L.count
				z.budget[i] += fund * L.count
			}
		}
	}
	return z
}

func (o *oracle) selectOrder() {
	r := &o.r
	for _, family := range o.labels {
		for _, L := range family {
			for v := 1; v <= L.u; v++ {
				r.Bound256 += envelope(L, v) * L.count
			}
		}
	}
	// A coarser local constant check for this finite oracle:
	// b<=4, W<=5, and v/2^floor(log2(v))<2. Thus each envelope
	// term <= 480 * 2^v * w(u-v); w(h)/2^h <= h+1 for h<=7.
	// Sum_{h=0..7}(h+1)=36.
	require(r.Bound256 <= scale*480*36*r.M, "bounded-dimension envelope")

	steps := make([]cost, o.all+1)
	mn, mx := make([]int64, o.all+1), make([]int64, o.all+1)
	for S := 1; S <= o.all; S++ {
		a := o.effects(S)
		steps[S] = a
		var total int64
		mn[S] = 1 << 62
		for z := S; z != 0; z &= z - 1 {
			e := z & -z
			i := index(e)
			total += a.c[i] - a.budget[i]
			if q := a.c[i] + mn[S^e]; q < mn[S] {
				mn[S] = q
			}
			if q := a.c[i] + mx[S^e]; q > mx[S] {
				mx[S] = q
			}
		}
		require(total <= 0, "sum of scores is positive")
	}
	r.Min256, r.Max256 = mn[o.all], mx[o.all]
	var full [64]byte
	S, remaining := o.all, ^uint64(0)
	for h := 63; h >= 0; h-- {
		a := &steps[S]
		// Unused original coordinates are always eligible at zero cost.
		eligible := remaining &^ o.masks[o.all]
		for z := S; z != 0; z &= z - 1 {
			i := index(z)
			if a.c[i] <= a.budget[i] {
				eligible |= uint64(1) << r.Active[i]
			}
		}
		require(eligible != 0, "no affordable bit")
		bit := bits.TrailingZeros64(eligible)
		full[h] = byte(bit)
		remaining &^= uint64(1) << bit
		for i, id := range r.Active {
			if bit != id {
				continue
			}
			require(S&(1<<i) != 0, "repeated selection")
			r.Paid256 += a.c[i]
			r.Budget256 += a.budget[i]
			if o.trace {
				t := len(r.Active)
				r.Selection = append(r.Selection, Step{
					LastBit: bit, Charge256: a.c[i], Budget256: a.budget[i],
					C256: append([]int64(nil), a.c[:t]...), B256: append([]int64(nil), a.budget[:t]...),
				})
			}
			S &^= 1 << i
		}
	}
	require(S == 0 && remaining == 0, "incomplete selection")
	r.OrderHex = hex.EncodeToString(full[:])
	// Find each subset's maximum by scanning the FORWARD order. The
	// pending suffix is the original full residual support after that bit,
	// without intersecting the two sides.
	tail := o.all
	for _, id := range full {
		for i, bit := range r.Active {
			if int(id) != bit {
				continue
			}
			r.Order = append(r.Order, bit)
			e := 1 << i
			tail &^= e
			for s := 1; s <= o.all; s++ {
				if s&e != 0 {
					o.nodes[s].parent = s ^ e
					o.nodes[s].tail = tail
				}
			}
		}
	}
	o.nodes[0].tail = o.all
}

type projected struct{ m, bias int }

// Traverse subsets in numeric order. Each parent is a proper subset,
// regardless of which bit is last in the chosen point order.
func (o *oracle) witness() {
	r := &o.r
	if r.Rows != 0 && r.Cols != 0 {
		r.PhysicalCost, r.ProjectedCost = int64(r.Cols), int64(r.Cols)
	}
	for s := 0; s <= o.all; s++ {
		z := &o.nodes[s]
		parent := &o.nodes[z.parent]
		drop := s != 0 && z.j < parent.j
		if drop {
			r.Drops++
		}
		z.reached = z.n[0] > 0 && z.n[1] > 0 && (s == 0 || (parent.reached && !parent.closed))
		var unions [2]int
		var heavy, long int64
		for side, family := range o.labels {
			for _, L := range family {
				if s&^L.m != 0 {
					continue
				}
				unions[side] |= L.m
				if s == 0 {
					continue
				}
				h := pc(z.tail & L.m)
				if 3*h >= 4*z.j {
					heavy += L.w16[s] * L.count
					long += L.count
					require(16*(z.j+z.j/12) <= 13*h, "long exponent")
				}
				// The potential keeps private and unreachable subsets too.
				edge := z.phi2 - parent.phi2
				r.P256 += L.count * b(L.u) * w(h) * L.w16[s] * edge * (scale / 32)
			}
		}
		common := z.tail & unions[0] & unions[1]
		z.closed = z.reached && drop && (z.j == 0 || heavy >= 4*z.k)
		if o.trace {
			level := z.j
			if s == 0 {
				level = -1
			} // infinity
			r.Nodes = append(r.Nodes, Mark{
				Mask: o.masks[s], Parent: o.masks[z.parent], Rows: z.n[0], Cols: z.n[1],
				J: level, K: z.k, Heavy16: heavy, LongCount: long, Drop: drop,
				Reached: z.reached, CommonTail: common != 0, Close: z.closed,
			})
		}
		if !z.reached {
			continue
		}
		r.Reached++
		if common == 0 {
			r.Leaves++
		}
		if drop {
			r.Marked++
		}
		if z.closed {
			r.ClosedMasks = append(r.ClosedMasks, o.masks[s])
			switch {
			case common == 0:
				r.CloseLeaf++
			case z.j == 0:
				r.CloseZero++
			default:
				r.ClosePositive++
			}
		} else if s != 0 {
			// First prefix on which the current level was reached.
			c := s
			for o.nodes[o.nodes[c].parent].j == z.j {
				c = o.nodes[c].parent
			}
			anchor := &o.nodes[c]
			require(z.j > 0 && !anchor.closed && anchor.reached, "open anchor")
			require(3*(pc(s)-pc(c)) < 4*z.j, "short boundary")
			var short int64
			for _, family := range o.labels {
				for _, L := range family {
					if s&^L.m == 0 && 3*pc(anchor.tail&L.m) < 4*z.j {
						short += L.count
					}
				}
			}
			require(2*short > z.n[0]+z.n[1], "short majority")
		}
		// Compute the projected charge from scratch on the physical
		// support of this subset, independently of its parent's grouping.
		var groups, offsets [2]int64
		for side, family := range o.labels {
			g := make(map[projected]bool)
			h := make(map[int]bool)
			for _, L := range family {
				if s&^L.m == 0 {
					g[projected{L.m & common, L.bias}] = true
					h[L.bias] = true
				}
			}
			groups[side], offsets[side] = int64(len(g)), int64(len(h))
			if !z.closed {
				// For each child, one unit per participating parent group
				// on this side, before the child performs any new folds.
				for key := range g {
					r.ProjectedCost += int64(pc(key.m))
				}
			}
		}
		if s != 0 {
			r.PhysicalCost += z.n[0] + z.n[1]
		}
		if z.closed {
			r.PhysicalCost += tau(z.n[0], z.n[1])
			r.ProjectedCost += tau(groups[0], groups[1])
		} else {
			local := tau(offsets[0], offsets[1])
			r.PhysicalCost += local
			r.ProjectedCost += local
		}
	}
	require(r.P256 == r.Paid256, "independent potential differs from payments")
	require(r.Min256 <= r.P256 && r.P256 <= r.Max256, "potential outside order range")
	require(r.P256 <= r.Budget256 && r.Budget256 <= r.Bound256, "budget bound")
	require(r.ProjectedCost <= r.PhysicalCost, "projection increased cost")
}

// Test a formal basis at every integer index -64..64. This is stronger
// than one random F, and does not read any coefficient from a padding
// convention. The sum of all selected terms for a physical pair must
// be the point mass at its true intersection, even before zero extension.
func (o *oracle) symbolic() {
	e := &o.e
	out := make(map[uint64]int64)
	for _, x := range o.labels[0] {
		var result int64
		for _, y := range o.labels[1] {
			var weight [129]int64
			common := x.m & y.m
			for s := common; ; s = (s - 1) & common {
				z := &o.nodes[s]
				if z.reached {
					neg := pop(o.masks[s] & (e.P ^ e.Q))
					base := o.c + x.bias + y.bias - neg
					if z.closed {
						unprocessed := o.masks[common&z.tail]
						base += pop(unprocessed) - 2*pop(unprocessed&(e.P^e.Q))
					}
					h := pc(s)
					require(base >= -64 && base+h <= 64, "coefficient index")
					for i := 0; i <= h; i++ {
						a := choose(h, i)
						if (neg+h-i)&1 != 0 {
							a = -a
						}
						weight[64+base+i] += a
					}
				}
				if s == 0 {
					break
				}
			}
			real := pop(x.original & y.original)
			for i, a := range weight {
				if i == 64+real {
					a--
				}
				require(a == 0, "symbolic coefficient mismatch")
			}
			o.r.VerifiedCells += x.count * y.count
			if e.F != nil {
				require(real < len(e.F), "F does not cover observed intersection")
			}
			if e.Answer != nil {
				require(e.F != nil && e.Input != nil, "Answer needs F and Input")
				result += e.F[real] * y.input
			}
		}
		out[x.original] = result
	}
	require(o.r.VerifiedCells == int64(len(e.Rows))*int64(len(e.Cols)), "lost cells")
	if e.Answer != nil {
		for i, x := range e.Rows {
			require(out[x] == e.Answer[i], "Answer mismatch")
		}
		o.r.AnswerChecked = true
	}
}

func check(e Example, trace bool) Report {
	defer func() {
		if err := recover(); err != nil {
			panic(fmt.Sprintf("%s: %v", e.Name, err))
		}
	}()
	o := oracle{e: e, trace: trace}
	if o.prepare() {
		o.selectOrder()
		o.witness()
		o.symbolic()
	}
	return o.r
}

// The masks given here are residuals. Convert to actual labels for
// interoperability with the JSON format of the other standalone oracles.
func fixture(name string, U, V []uint64, p, q uint64) Example {
	e := Example{Name: name, P: p, Q: q, F: make([]int64, 65)}
	for i := range e.F {
		e.F[i] = int64((17*i*i+3*i+9)%53 - 26)
	}
	for i, v := range V {
		e.Cols = append(e.Cols, v^q)
		e.Input = append(e.Input, int64(19*i-7))
	}
	if len(e.Input) > 0 {
		e.Input[0] = -1 << 63
	}
	for _, u := range U {
		x := u ^ p
		e.Rows = append(e.Rows, x)
		var sum int64
		for j, y := range e.Cols {
			sum += e.F[pop(x&y)] * e.Input[j]
		}
		e.Answer = append(e.Answer, sum)
	}
	return e
}

func examples() []Example {
	// 8193 labels contain bit 0, while 8192 contain bit 1. This crosses
	// j=12/13 and tests a half-integral phi without a large dense matrix.
	many := make([]uint64, 8191)
	for i := range many {
		many[i] = 15
	}
	many[8190] = 5
	return []Example{
		fixture("duplicates4", []uint64{0, 3, 5, 11, 11}, []uint64{3, 7, 10, 12}, 5, 10),
		fixture("zero-level4", []uint64{3, 12}, []uint64{3, 12}, 5, 11),
		// C={3} (mask 8) has n=6, j=2, K=8. Its single long label
		// has W=2. Equality with K/4 MUST close the entire node.
		fixture("weighted-tie6", []uint64{34, 53, 21, 11, 18, 25}, []uint64{53, 35, 35, 9, 10, 28, 59}, 57, 49),
		fixture("mixed8", []uint64{255, 199, 231, 95, 129, 19, 77, 8, 36, 49}, []uint64{223, 115, 153, 128, 135, 187, 120, 229, 192, 1, 38}, 0xa5, 0x4f),
		fixture("level13", many, []uint64{15, 3}, 5, 12),
	}
}

// Separately obtained by direct enumeration in V8. Compare potential,
// selected budgets, best/worst order, drop and closure sets, and both
// arithmetic counts. Marked includes leaves. Drops includes all private or
// unreachable subset edges. CloseZero/ClosePositive exclude leaves.
func golden(i int, r Report) {
	type signature struct {
		order, closed                                   string
		m, potential, budget, minimum, maximum          int64
		reached, leaves, drops, marked, zero, pos, leaf int
		physical, projected                             int64
	}
	want := []signature{
		{"[3 1 2 0]", "[5 8]", 45, 1086976, 1131520, 997888, 1239040, 7, 3, 10, 5, 0, 1, 1, 65, 58},
		{"[3 2 1 0]", "[1 2 4 8]", 16, 353280, 353280, 353280, 353280, 5, 2, 4, 4, 2, 0, 2, 14, 14},
		{"[3 5 1 4 2 0]", "[8 18 32]", 128, 9430400, 10224832, 7137920, 10489728, 13, 6, 26, 9, 0, 2, 1, 143, 136},
		{"[7 6 5 4 3 2 1 0]", "[8 20 24 40 48 64 128]", 778, 83481600, 91616112, 80546176, 97858816, 26, 10, 109, 22, 0, 7, 0, 432, 399},
		{"[2 3 1 0]", "[]", 131064, 6043296512, 6364655776, 5008594304, 6043296512, 16, 8, 5, 5, 0, 0, 0, 122885, 50},
	}
	got := signature{
		fmt.Sprint(r.Order), fmt.Sprint(r.ClosedMasks), r.M, r.P256, r.Budget256, r.Min256, r.Max256,
		r.Reached, r.Leaves, r.Drops, r.Marked, r.CloseZero, r.ClosePositive, r.CloseLeaf,
		r.PhysicalCost, r.ProjectedCost,
	}
	if got != want[i] {
		panic(fmt.Sprintf("%s: got %+v, want %+v", r.Name, got, want[i]))
	}
}

func main() {
	stdin := flag.Bool("stdin", false, "read successive Example JSON objects")
	trace := flag.Bool("trace", false, "include all active selection steps and all subset marks")
	inputs := flag.Bool("examples", false, "write the five input Example JSON objects instead of results")
	flag.Parse()
	if *stdin && *inputs {
		panic("choose either -stdin or -examples")
	}
	enc := json.NewEncoder(os.Stdout)
	emit := func(v interface{}) {
		if err := enc.Encode(v); err != nil {
			panic(err)
		}
	}
	if *stdin {
		dec := json.NewDecoder(os.Stdin)
		for {
			var e Example
			err := dec.Decode(&e)
			if err == io.EOF {
				return
			}
			if err != nil {
				panic(err)
			}
			emit(check(e, *trace))
		}
	}
	for i, e := range examples() {
		if *inputs {
			emit(e)
			continue
		}
		r := check(e, *trace)
		golden(i, r)
		emit(r)
	}
}
