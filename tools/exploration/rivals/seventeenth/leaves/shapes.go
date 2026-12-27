package main

// Named families from LEAVES.md and ODD.md. A root is a bit in a
// neighbourhood mask. Explicit relabellings avoid canonical-form imports.
type graph []int

func (g graph) link(i, j int) {
	if i == j {
		panic("loop")
	}
	g[i] |= 1 << j
	g[j] |= 1 << i
}
func (g graph) clique(lo, hi int) {
	for i := lo; i < hi; i++ {
		for j := lo; j < i; j++ {
			g.link(i, j)
		}
	}
}
func (g graph) join(a, b, c int) {
	for i := a; i < b; i++ {
		for j := b; j < c; j++ {
			g.link(i, j)
		}
	}
}

func classified(n int, visit func(graph, int)) {
	both := func(g graph) {
		for z := 0; z <= n; z++ {
			visit(g, z)
		}
	}
	star := make(graph, n)
	star.join(0, 1, n)
	both(star)
	if n >= 3 {
		double := make(graph, n)
		double.join(0, 2, n)
		both(double)
		double.link(0, 1)
		both(double)
	}
	for h := 0; h <= n/2; h++ {
		if n == 2 && h == 1 {
			continue
		}
		g := make(graph, n)
		g.clique(0, n)
		for i := 0; i < h; i++ {
			g[2*i] &^= 1 << (2*i + 1)
			g[2*i+1] &^= 1 << (2 * i)
		}
		both(g)
	}
	if n >= 5 {
		g := make(graph, n)
		g.join(0, 2, n-2)
		g.link(0, n-2)
		g.link(n-2, n-1)
		g.link(n-1, 1)
		both(g) // t=1 includes the 5-cycle
	}
	if n == 8 {
		g := make(graph, n)
		a := []int{0, 2, 1, 3}
		for i := range 4 {
			g.link(i, (i+1)%4)
			g.link(4+a[i], 4+a[(i+1)%4])
			g.link(i, i+4)
		}
		both(g)
	}
	if n == 10 {
		g := make(graph, n)
		var pairs []int
		for i := range 5 {
			for j := range i {
				pairs = append(pairs, 1<<i|1<<j)
			}
		}
		for i, a := range pairs {
			for j, b := range pairs[:i] {
				if a&b == 0 {
					g.link(i, j)
				}
			}
		}
		both(g)
	}
	// In the two extra odd families the distinguished root is last.
	if n >= 3 {
		a := n - 2
		for _, f := range []int{1, a - 1, a} {
			if f == 0 {
				continue
			}
			g := make(graph, n)
			g.join(0, a, a+1)
			g.link(a, n-1)
			for i := range f {
				g.link(i, n-1)
			}
			visit(g, n-1)
		}
	}
	if n >= 5 {
		a := n - 3
		g := make(graph, n)
		g.join(0, a, a+2)
		g.link(0, n-1)
		g.link(a, n-1)
		visit(g, n-1)
	}
}

func edge(i, j int) int {
	if i < j {
		i, j = j, i
	}
	return 1 << (i*(i-1)/2 + j)
}
func decode(n, code int) graph {
	g := make(graph, n)
	for i := range n {
		for j := range i {
			if code&edge(i, j) != 0 {
				g.link(i, j)
			}
		}
	}
	return g
}

func relabel(g graph, visit func(int, []int)) {
	var order [8]int
	for i := range g {
		order[i] = i
	}
	var walk func(int, int)
	walk = func(i, mask int) {
		if i == len(g) {
			visit(mask, order[:len(g)])
			return
		}
		for j := i; j < len(g); j++ {
			order[i], order[j] = order[j], order[i]
			next := mask
			for k := range i {
				if g[i]>>k&1 != 0 {
					next |= edge(order[i], order[k])
				}
			}
			walk(i+1, next)
			order[i], order[j] = order[j], order[i]
		}
	}
	walk(0, 0)
}
