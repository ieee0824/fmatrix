package factorgrid

import (
	"math/bits"
	"testing"
)

// Replace arbitrary subsets of the ORIGINAL sums, including single-use
// gates and dependent pairs, without any structural lemmas.
func minTapeWords(a tapeGraph) int {
	base := a.inputs + len(a.products) + 1
	names := make([]int, base+len(a.gates))
	best := maxBandInt
	for keep := 0; keep < 1<<len(a.gates); keep++ {
		for i := 1; i < base; i++ {
			names[i] = 1
		}
		cost := len(a.roots)
		for i, g := range a.gates {
			r := names[g.x] + names[g.y]
			if keep>>i&1 == 1 {
				cost += r + 1
				r = 1
			}
			names[base+i] = r
		}
		for _, j := range a.roots {
			cost += names[j]
		}
		best = min(best, cost)
	}
	return best
}

func TestMergeTapeExhaustive(t *testing.T) {
	a := make([]int64, 12)
	for mask := range 1 << len(a) {
		for j := range a {
			a[j] = int64(mask >> j & 1)
		}
		for _, mode := range []MergeMode{MergeBalanced, MergePrefix} {
			p, e := CompileMerge(a, 3, 4, MergeOptions{Mode: mode})
			if e != nil {
				t.Fatal(e)
			}
			want := minTapeWords(unpackTape(&p.program))
			q, e := p.Tape(MergeTrimTape)
			if e != nil {
				t.Fatal(e)
			}
			z := q.Layout()
			if z.Upper != z.Extra || z.References+z.Headers != want {
				t.Fatal(mask, mode, z, want)
			}
		}
	}
}

func TestMergeTapeOddCycle(t *testing.T) {
	// U=a+b, V=U+z, W=c+d, P=U+W, Q=V+W.
	// The five shared sums form an odd cycle U,P,W,Q,V.
	b := linearBuilder{inputs: 6, limit: 20}
	u := b.add(1, 2)
	v, w := b.add(u, 3), b.add(4, 5)
	p, q := b.add(u, w), b.add(v, w)
	c, ok := b.finish([]wire{p, b.add(p, 6), q, b.add(q, 6), v})
	if !ok {
		t.Fatal("build")
	}
	x, e := (&MergeTree{program: c}).Tape(MergeTrimTape)
	if e != nil {
		t.Fatal(e)
	}
	z := x.Layout()
	if z.Edges != 5 || z.Candidates != 5 || z.Extra != 2 || z.Upper != 2 ||
		z.References+z.Headers != 25 || minTapeWords(unpackTape(&c)) != 25 {
		t.Fatal(z)
	}
}

func TestMergeTapeCover(t *testing.T) {
	const n = 6
	var pairs [][2]int
	for i := range n {
		for j := range i {
			pairs = append(pairs, [2]int{i, j})
		}
	}
	graphs := 0
next:
	for mask := range 1 << len(pairs) {
		g := make([]tapeLinks, n)
		var in, out [n]int
		for j, p := range pairs {
			if mask>>j&1 == 0 {
				continue
			}
			a, b := p[0], p[1]
			in[a]++
			out[b]++
			if in[a] > 2 || out[b] > 2 {
				continue next
			}
			g[a].push(b)
			g[b].push(a)
		}
		graphs++
		independent := func(k int) bool {
			for j, p := range pairs {
				if (mask>>j)&(k>>p[0])&(k>>p[1])&1 == 1 {
					return false
				}
			}
			return true
		}
		best := 0
		for k := range 1 << n {
			if independent(k) {
				best = max(best, bits.OnesCount(uint(k)))
			}
		}
		take, upper := tapeIndependent(g)
		choice := 0
		for j, v := range take {
			if v {
				choice |= 1 << j
			}
		}
		got := bits.OnesCount(uint(choice))
		if !independent(choice) || upper < best || got > best || 3*got < 2*upper {
			t.Fatal(mask, best, got, upper)
		}
	}
	t.Log(graphs, "bounded directed graphs")
}
