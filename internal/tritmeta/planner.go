package tritmeta

// Planner searches binary joins whose intermediate products fit
// in one 32-bit word. Each join may keep a state of 1..4 bytes.
// Drop the planner after building the required plans.
const MaxProbes = 16

type Planner struct {
	dp [MaxProbes + 1][5][MaxBytes + 1]choice
}
type choice struct {
	count              uint32
	split, left, right uint8
}

// NewPlanner minimizes state counts subject to an independent
// symbol-access budget. To read a leaf of the left child, its own
// root state comes from the join. The extra bytes used by the join
// (including the parent's root) equal the right child's width.
func NewPlanner() *Planner {
	p := new(Planner)
	for c := 1; c <= MaxProbes; c++ {
		p.dp[c][1][1] = choice{count: alphabet}
		for n := 2; n <= min(MaxBytes, 1<<(c-1)); n++ {
			for a := 1; a <= n/2; a++ {
				for u := 1; u <= min(3, a, c-1); u++ {
					for v := 1; v <= min(4-u, n-a, c-1); v++ {
						x := p.dp[c-v][u][a].count
						y := p.dp[c-u][v][n-a].count
						if x == 0 || y == 0 {
							continue
						}
						for w := 1; w <= u+v; w++ {
							z := roundProduct(uint64(x), uint64(y), u+v-w)
							d := &p.dp[c][w][n]
							if d.count == 0 || z < uint64(d.count) {
								*d = choice{uint32(z), uint8(a), uint8(u), uint8(v)}
							}
						}
					}
				}
			}
		}
	}
	return p
}

// Short chooses the lowest worst-case byte count within this model
// at the information-theoretic prefix length. It returns nil when
// the required cardinality cannot be represented with MaxProbes.
// New still gives a length-optimal 64-bit plan in that case.
func (s *Planner) Short(labels int) *Plan {
	n := Prefix(labels)
	for c := 1; c <= MaxProbes; c++ {
		for w := 1; w <= 4; w++ {
			q := uint64(s.dp[c][w][n].count)
			if !fits(q, w, labels) {
				continue
			}
			p := &Plan{n: n, labels: labels, width: w, probes: c, radix: q, tree: make([]join, n-1)}
			s.fill(p.tree, c, w, n)
			return p
		}
	}
	return nil
}

func (s *Planner) fill(tree []join, c, w, n int) {
	if n == 1 {
		return
	}
	d := s.dp[c][w][n]
	a, u, v := int(d.split), int(d.left), int(d.right)
	tree[0] = join{d.split, d.left, d.right, uint8(u + v - w), s.dp[c-u][v][n-a].count}
	s.fill(tree[1:], c-v, u, a)
	s.fill(tree[a:], c-u, v, n-a)
}
