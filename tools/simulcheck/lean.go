package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/depthplan"
	"fmatrix/internal/tritmeta"
)

// Compress consecutive five-row groups. Keep all remaining rows in
// ordinary five-trit storage with no placeholder or dummy output.
type leanPlan struct {
	m, k, n, groups, t          int
	left                        []byte
	right, marked, tree, column [benchpair.Changes][]byte
	swap                        *leanColumnBlock
	codec                       *tritmeta.Plan
	flags                       [benchpair.Changes]bool
	limit                       int
	normal, wide                leanTable
	repair                      *roomRepair
	best, whole, stay           []depthplan.Band
}
type leanTable struct {
	rule ladderPlan
	xy   [256][2]float32
}

func (p *leanTable) init(k, n int, loose bool) {
	p.rule = ladderPlan{v: ladderChoice(k, 2, loose), h: n, good: make([]int32, n)}
	for i, r := range tritTable {
		var x [7]int
		for j, z := range r {
			x[j] = int(z)
		}
		pair := p.rule.v.encode(x)
		p.xy[i] = [2]float32{float32(pair[0]) * scaledUnit, float32(pair[1]) * scaledUnit}
	}
}
func leanStore(a []int8, m, k int) []byte {
	dst := make([]byte, (len(a)+4)/5)
	for i := range m / 5 {
		for j := range k {
			x := a[i*5*k+j:]
			dst[i*k+j] = tritCode(x[0], x[k], x[2*k], x[3*k], x[4*k])
		}
	}
	copy(dst[(m/5)*k:], storePlain(a[(m/5)*5*k:]))
	return dst
}

func (r *rowData) leanPlan() *leanPlan {
	m, k, n := r.m, r.k, r.n
	if m < 5 || m > 1<<15 || n < 5 || n > 1<<15 || n%5 != 0 || k < 1 || k > 3072 {
		panic("left packing shape")
	}
	t := 2*(m/5) + m%5
	p := &leanPlan{m: m, k: k, n: n, groups: m / 5, t: t, left: leanStore(r.a, m, k), repair: roomRepairTable(k)}
	p.normal.init(k, n, false)
	p.wide.init(k, n, true)
	p.limit = min(k, p.normal.rule.v.q-1-128)
	p.swap = newLeanColumn(k, n)
	for j, b := range r.b {
		p.right[j] = storePlain(b)
		support := leanBound(p.right[j], k, n)
		p.flags[j] = support <= p.limit
		if p.swap != nil {
			p.column[j] = p.swap.mark(p.right[j], support)
		}
		if j == 0 && len(p.right[0]) >= tritmeta.Prefix(k+1) {
			p.codec = tritmeta.NewPlanner().Short(k + 1)
			if p.codec == nil {
				p.codec = tritmeta.New(k + 1)
			}
		}
		if p.codec != nil {
			p.tree[j] = append([]byte(nil), p.right[j]...)
			p.codec.Pack(p.tree[j], p.tree[j], support)
		}
		if len(p.right[j]) >= leanPrefix {
			p.marked[j] = append([]byte(nil), p.right[j]...)
			leanPut(p.marked[j], p.flags[j])
		}
	}
	shape := depthplan.Shape{Rows: t, Cols: n, Inner: k, Words: int64(m) * int64(n)}
	unit := 2 - t%2
	a := shape.ShortestOn(unit, 1)
	if len(a) == 0 {
		panic("left packing capacity")
	}
	p.best = shape.FewestOn(depthplan.Calls(a), unit, 1)
	if d := (m - t) * n / (t + n); d > 0 {
		calls := 1 + (k-1)/d
		p.whole = []depthplan.Band{{Rows: t, Calls: calls, Depth: 1 + (k-1)/calls}}
	}
	if (m-t)*n >= k*(n+1) {
		for rem := t; rem > 0; {
			rows := min(rem, ((m-t+rem)*n-k*n)/(k+n))
			p.stay = append(p.stay, depthplan.Band{Rows: rows, Calls: 1, Depth: k})
			rem -= rows
		}
	}
	return p
}

type leanPolicy uint8

const (
	leanScan leanPolicy = iota
	leanMark
	leanBit
	leanTree
	leanColumn
	leanLoose
)

type leanMode struct {
	name           string
	parts          []depthplan.Band
	policy         leanPolicy
	stay, external bool
}

func (p *leanPlan) modes() []leanMode {
	return []leanMode{
		{"lean", p.best, leanScan, false, false},
		{"whole", p.whole, leanScan, false, false},
		{"stay", p.stay, leanScan, true, false},
		{"open", []depthplan.Band{{Rows: p.t, Calls: 1, Depth: p.k}}, leanScan, false, true},
		{"mark", p.best, leanMark, false, false},
		{"bit", p.best, leanBit, false, false},
		{"tree", p.best, leanTree, false, false},
		{"column", p.best, leanColumn, false, false},
		{"loose", p.best, leanLoose, false, false},
	}
}

// If a short input has no room for the flag, scan it. A false flag
// only asks for the full-depth bound. No probability is used to accept.
func (p *leanPlan) choose(j int, mode leanPolicy) (b leanSource, tab *leanTable, bound int) {
	b.data = p.right[j]
	safe := false
	bound = p.limit
	switch {
	case mode == leanMark && p.marked[j] != nil:
		b.data = p.marked[j]
		safe = b.decodeBit()
	case mode == leanColumn && p.swap != nil:
		b.data = p.column[j]
		bound = p.swap.read(&b)
		safe = bound <= p.limit
	case mode == leanTree && p.codec != nil:
		b.data, b.prefix = p.tree[j], p.codec.Bytes()
		bound = p.codec.Unpack(b.head[:], b.data)
		safe = bound <= p.limit
	case mode == leanBit:
		safe = p.flags[j]
	case mode == leanLoose:
	default:
		bound = leanBound(b.data, p.k, p.n)
		safe = bound <= p.limit
	}
	if safe {
		return b, &p.normal, bound
	}
	return b, &p.wide, p.k
}
