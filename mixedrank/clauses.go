package mixedrank

// Vertices 2*i and 2*i+1 express variable i and its negation.
type binaryClauses [][]int

func (c *binaryClauses) variable() int {
	i := len(*c)
	*c = append(*c, nil, nil)
	return i
}

func (c binaryClauses) imply(a, b int) {
	c[a] = append(c[a], b)
	c[b^1] = append(c[b^1], a^1)
}
func (c binaryClauses) force(a int) { c.imply(a^1, a) }

// In addition to sparse equality we must forbid a redundant
// component alongside any other selected positive-rank component.
// The forward and backward scans encode these pairwise exclusions
// in linear size. We need only lower implications for the prefix OR.
func (p partList) exclude(c *binaryClauses) {
	if len(p.terms) <= 1 {
		return
	}
	sign := 0
	if !p.side.row {
		sign = 1
	}
	for pass := range 2 {
		previous := -1
		for j := range p.terms {
			if pass != 0 {
				j = len(p.terms) - j - 1
			}
			term := p.terms[j]
			if term.rank == 0 {
				if previous >= 0 {
					for _, e := range term.blocks {
						c.imply(2*(e+2)+sign, previous^1)
					}
				}
				continue
			}
			if previous >= 0 && term.gate >= 2 {
				c.imply(2*term.gate+sign, previous^1)
			}
			now := c.variable()
			if previous >= 0 {
				c.imply(previous, now)
			}
			for _, e := range term.blocks {
				c.imply(2*(e+2)+sign, now)
			}
			previous = now
		}
	}
}

// Iterative Kosaraju. Complementing both literals gives the reverse
// graph, so one incidence list serves for both passes.
func (c binaryClauses) solution(blocks int) []bool {
	post := make([]int, 0, len(c))
	mark := make([]int, len(c))
	stack := make([]int, 0, len(c))
	for s := range c {
		if mark[s] != 0 {
			continue
		}
		mark[s] = 1
		stack = append(stack, s)
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			next := mark[v] - 1
			if next == len(c[v]) {
				post = append(post, v)
				stack = stack[:len(stack)-1]
			} else {
				j := c[v][next]
				mark[v]++
				if mark[j] == 0 {
					mark[j] = 1
					stack = append(stack, j)
				}
			}
		}
	}
	clear(mark)
	group := 0
	for i := len(post) - 1; i >= 0; i-- {
		root := post[i]
		if mark[root] != 0 {
			continue
		}
		group++
		mark[root] = group
		stack = append(stack, root)
		for len(stack) > 0 {
			u := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, v := range c[u^1] {
				j := v ^ 1
				if mark[j] == 0 {
					mark[j] = group
					stack = append(stack, j)
				}
			}
		}
	}
	for i := 0; i < len(mark); i += 2 {
		if mark[i] == mark[i+1] {
			return nil
		}
	}
	mask := make([]bool, blocks)
	for i := range mask {
		mask[i] = mark[2*(i+2)] > mark[2*(i+2)+1]
	}
	return mask
}
