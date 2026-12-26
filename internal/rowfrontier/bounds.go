package rowfrontier

import (
	"math"

	"fmatrix/internal/roworder"
)

// Prices and tree costs are counted in units of 1/4096 of one reference.
const scale int64 = 4096

// Report compares the unpriced forest, the same forest with matching
// cardinality and divisibility constraints, and a family of priced forests.
// The first stage uses just one Kruskal sweep without any matching.
type Report struct {
	Plain, Integral, Priced Cost
	Trees, MaxArcs          int
	Probes                  int64
}

type problem struct {
	graph                    *roworder.Graph
	n                        int
	original, singles, total int64
	baseGain, unit           int64
	src                      sources
	edges                    []Edge
	fees                     []int64
}

func gcd(x, y int64) int64 {
	for y != 0 {
		x, y = y, x%y
	}
	return x
}

func prepare(g *roworder.Graph) *problem {
	n := len(g.Groups)
	p := &problem{graph: g, n: n, original: int64(len(g.Empty)), src: newSources(n),
		edges: make([]Edge, len(g.Edges)), fees: make([]int64, n)}
	for _, v := range g.Groups {
		p.original += int64(len(v.Rows))
		p.total += int64(len(v.IDs))
		if len(v.IDs) == 1 {
			p.singles++
		}
	}
	arc := func(u, v, dist int) {
		gain := int64(len(g.Groups[v].IDs) - dist)
		if gain <= 0 {
			return
		}
		p.src.out[u] = append(p.src.out[u], v)
		if p.baseGain == 0 {
			p.baseGain = gain
		}
		p.unit = gcd(p.unit, max(gain-p.baseGain, p.baseGain-gain))
	}
	for _, e := range g.Edges {
		arc(e.U, e.V, e.Distance)
		arc(e.V, e.U, e.Distance)
	}
	return p
}

func (p *problem) forest(price []int64) Forest {
	for i, v := range p.graph.Groups {
		p.fees[i] = int64(len(v.IDs))*scale + price[i]
	}
	for i, e := range p.graph.Edges {
		p.edges[i] = Edge{e.U, e.V, int64(e.Distance)*scale + price[e.U] + price[e.V]}
	}
	return Build(p.fees, p.edges)
}

// For q ordinary edges the path has exactly q distinct departures. Their
// targets are distinct. A matching overestimates what those departures
// can earn in prices. The other sum of vertex prices, paid once per row,
// cancels the price in the separate-root cost.
func (p *problem) curve(f Forest, price []int64, chosen []int) []int64 {
	values := make([]int64, 1+min(len(f.Merges), len(chosen)))
	values[0] = p.total * scale
	for i := range len(values) - 1 {
		values[i+1] = values[i] - f.Merges[i].Gain - price[chosen[i]]
	}
	return values
}

func (p *problem) lower(values []int64, integral bool) Cost {
	if p.n == 0 {
		return Cost{}
	}
	b := Cost{Reads: math.MaxInt64, Relaxed: math.MaxInt64, Joint: math.MaxInt64}
	for q, value := range values {
		// Bound R for this q before minimizing over q. Every selected
		// change saves an integer congruent to baseGain modulo unit.
		r := max(int64(p.n), (value+scale-1)/scale)
		if integral {
			x := p.total - int64(q)*p.baseGain
			if p.unit == 0 {
				if x < r {
					continue
				}
				r = x
			} else {
				r += ((x-r)%p.unit + p.unit) % p.unit
			}
			if r > p.total-int64(q) {
				continue
			}
		}
		starts := int64(p.n - q)
		b.Reads = min(b.Reads, r)
		b.Relaxed = min(b.Relaxed, r-starts)
		b.Joint = min(b.Joint, 3*r-starts)
	}
	if b.Reads == math.MaxInt64 {
		panic("rowfrontier: no feasible count")
	}
	if integral {
		// Every distinct nonsingleton pays at least one in L.
		b.Relaxed = max(b.Relaxed, int64(p.n)-p.singles)
		b.Joint = max(b.Joint, 2*b.Reads+b.Relaxed)
	}
	b.Loop = 15*p.original + p.singles + 9*b.Relaxed
	b.Bytes = 4*p.original + 2*b.Reads
	return b
}

type objective struct {
	weight, discount, upper int64 // weight*R - discount*starts
}

func (p *problem) improve(goal objective, rounds int, best []int64, base Forest, selected []int) int {
	price := make([]int64, p.n)
	// The previous objective may have left priced root fees in scratch.
	for i, v := range p.graph.Groups {
		p.fees[i] = int64(len(v.IDs)) * scale
	}
	f, chosen := base, selected
	for trial := 0; trial <= rounds; trial++ {
		if trial > 0 {
			f = p.forest(price)
			chosen = p.src.choose(price)
		}
		values := p.curve(f, price, chosen)
		if len(values) != len(best) {
			panic("rowfrontier: changing matching rank")
		}
		var q int
		low := int64(math.MaxInt64)
		for k, v := range values {
			best[k] = max(best[k], v)
			cost := v*goal.weight - int64(p.n-k)*scale*goal.discount
			if cost < low {
				low, q = cost, k
			}
		}
		if trial == rounds || low >= goal.upper*scale {
			return trial
		}
		// A supergradient of the concave fixed-price lower bound is
		// tree degree minus one minus the selected source indicator.
		d := f.degrees(p.fees, q)
		for _, i := range chosen[:q] {
			d[i]--
		}
		var norm int64
		for i := range d {
			d[i]--
			norm += int64(d[i]) * int64(d[i])
		}
		if norm == 0 {
			return trial
		}
		step := max(int64(1), (goal.upper*scale-low)/(norm*goal.weight)/(1+int64(trial/8)))
		for i, x := range d {
			// The cap and step schedule affect strength only. Each
			// evaluated price vector yields a valid integer bound.
			const capPrice = 65535 * scale
			price[i] = max(-capPrice, min(capPrice, price[i]+step*int64(x)))
		}
	}
	panic("rowfrontier: invalid iteration")
}

// Analyze takes a graph from roworder.Build. The achievable costs guide
// the steps only and may come from different schedules. A budget of zero
// gives the two unpriced bounds. Otherwise each objective gets up to
// rounds additional sweeps. No exact path solver is required.
func Analyze(g *roworder.Graph, upper Cost, rounds int) Report {
	if rounds < 0 || rounds > 4096 || upper.Reads < 0 || upper.Reads > 1<<32 ||
		upper.Relaxed < 0 || upper.Relaxed > 1<<32 || upper.Joint < 0 || upper.Joint > 3<<32 {
		panic("rowfrontier: invalid budget or upper costs")
	}
	p := prepare(g)
	price := make([]int64, p.n)
	f := p.forest(price)
	report := Report{Trees: 1}
	all := p.curve(f, price, p.src.order)
	report.Plain = p.lower(all, false)
	chosen := p.src.choose(price)
	best := all[:min(len(f.Merges), len(chosen))+1]
	report.MaxArcs = len(best) - 1
	report.Integral = p.lower(best, true)
	if len(best) > 1 && rounds > 0 {
		for _, goal := range []objective{{1, 0, upper.Reads}, {1, 1, upper.Relaxed}, {3, 1, upper.Joint}} {
			report.Trees += p.improve(goal, rounds, best, f, chosen)
		}
	}
	report.Priced = p.lower(best, true)
	report.Probes = p.src.probes
	return report
}
