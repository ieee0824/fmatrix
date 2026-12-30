// Command priceinterval verifies the integer minimum on one complete price
// interval. It uses no planner code, precomputed move table, or input files.
package main

import "fmt"

const (
	width  = 10
	n      = width + 1
	num    = 340
	den    = 181
	limit  = 606
	radius = 512
)

func check(ok bool, why string) {
	if !ok {
		panic(why)
	}
}

// t is the number of children strictly between the two end children.
func extra(t int) int  { return t * (t + 1) * (t + 5) / 6 }
func margin(t int) int { return t * (t + 3) / 2 }

type node struct {
	leaves, cost, t int
}

type grid [n][n]node
type counts [n][n]int

// Use the smaller arity at a tie. There is no maximum degree in this bound.
func reference(w, p, q int) (grid, node) {
	var g grid
	var root node
	for a := 0; a <= w; a++ {
		for b := 0; b <= w && a+b <= w+1; b++ {
			if a == 0 || b == 0 {
				g[a][b].leaves = 1
				continue
			}
			x, y, z := g[a-1][b], g[a][b-1], g[a-1][b-1]
			price := p*z.leaves - q*z.cost
			t := 0
			for q*margin(t+1) < price {
				t++
			}
			u := node{x.leaves + y.leaves + t*z.leaves, x.cost + y.cost + t*z.cost + extra(t), t}
			g[a][b] = u
			if a+b == w+1 {
				root.leaves += u.leaves
				root.cost += u.cost
			}
		}
	}
	return g, root
}

type move struct {
	a, b, sign int
	growth     int
	penalty    int
}

func edit(g *grid, a, b, sign int) move {
	z, t := g[a-1][b-1], g[a][b].t
	check(t+sign >= 0, "negative middle count")
	dl := sign * z.leaves
	dc := sign*z.cost + extra(t+sign) - extra(t)
	return move{a, b, sign, dl, den*dc - num*dl}
}

// Mirror capacities are pooled. Only two moves need explicit multiplicities.
// Other repeated moves are deliberately underpriced for the lower bound.
func moves(g *grid) (move, move, []move) {
	var free, rare move
	paid := []move{{growth: -1, penalty: num}} // trimming
	for a := 1; a <= width; a++ {
		for b := 1; b <= a && a+b <= n; b++ {
			for sign := -1; sign <= 1; sign += 2 {
				if g[a][b].t+sign < 0 {
					continue
				}
				m := edit(g, a, b, sign)
				check(m.penalty >= 0, "nonoptimal reference")
				switch {
				case m.penalty == 0:
					check(a == 5 && b == 4 && sign == 1 && m.growth == 181, "unexpected tie")
					check(edit(g, a, b, 2).penalty > limit, "second free move")
					free = m
				case a == 8 && b == 3 && sign == -1:
					check(m.growth == -106 && m.penalty == 21, "rare move")
					check(edit(g, a, b, -2).penalty > limit, "second rare move")
					rare = m
				case m.penalty <= limit:
					check(2*m.growth <= m.penalty && -2*m.growth <= m.penalty, "insufficient radius")
					paid = append(paid, m)
				}
			}
		}
	}
	check(free.growth != 0 && rare.growth != 0, "missing special move")
	check(g[6][5].t == 80 && edit(g, 6, 5, -1).penalty == 7127 &&
		edit(g, 6, 5, 1).penalty > limit, "top root not fixed")
	return free, rare, paid
}

type trace struct {
	cost, rare int
	last       move
}

type paths [2*radius + 1]trace

// Index radius+i denotes a signed change of i leaves, excluding free moves.
func shortest(rare move, paid []move) paths {
	var dp paths
	for i := range dp {
		dp[i].cost = limit + 1
	}
	for j := 0; j <= 2; j++ {
		check(-j*rare.growth+(limit-j*rare.penalty)/2 <= radius, "walk out of bounds")
		dp[radius+j*rare.growth] = trace{cost: j * rare.penalty, rare: j}
	}
	for cost := 0; cost <= limit; cost++ {
		for i := range dp {
			if dp[i].cost != cost {
				continue
			}
			for _, m := range paid {
				next := cost + m.penalty
				if next > limit {
					continue
				}
				j := i + m.growth
				check(j >= 0 && j < len(dp), "missing walk")
				if next < dp[j].cost {
					dp[j] = trace{cost: next, last: m}
				}
			}
		}
	}
	return dp
}

type plan struct {
	plus, minus counts
	trim        int
}

func witness(dp *paths, free, rare move, target int) (plan, int) {
	best, pos, copies := limit+1, -1, 0
	for j := 0; j <= 2*(2+2+80); j++ {
		i := radius + target - j*free.growth
		if i >= 0 && i < len(dp) && dp[i].cost < best {
			best, pos, copies = dp[i].cost, i, j
		}
	}
	check(pos >= 0, "no certificate within limit")
	var p plan
	p.plus[free.a][free.b] = copies
	for dp[pos].last.penalty != 0 {
		m := dp[pos].last
		switch m.sign {
		case -1:
			p.minus[m.a][m.b]++
		case 1:
			p.plus[m.a][m.b]++
		case 0:
			p.trim++
		}
		pos -= m.growth
	}
	p.minus[rare.a][rare.b] += dp[pos].rare
	return p, best
}

func take(left *int, available int) int {
	x := *left
	if x > available {
		x = available
	}
	*left -= x
	return x
}

// Realize the edits on distinct parents, propagating the actual counts of all
// children. Check the fee from arities, independently of the path penalties.
func realize(g *grid, p plan) (int, int) {
	var y counts
	for a := 1; a <= width; a++ {
		y[a][n-a] = 1
	}
	cost := 0
	for sum := n; sum >= 2; sum-- {
		for a := sum - 1; a >= 1; a-- {
			b := sum - a
			i, j := a, b
			if i < j {
				i, j = j, i
			}
			u, t := y[a][b], g[a][b].t
			plus := take(&p.plus[i][j], u)
			minus := take(&p.minus[i][j], u-plus)
			check(t > 0 || minus == 0, "missing middle child")
			check(t+2 <= 82 && (plus == 0 || t+3 <= 82), "degree above 82")
			y[a-1][b] += u
			y[a][b-1] += u
			y[a-1][b-1] += u*t + plus - minus
			cost += (u - plus - minus) * extra(t)
			if plus != 0 {
				cost += plus * extra(t+1)
			}
			if minus != 0 {
				cost += minus * extra(t-1)
			}
		}
	}
	check(p.plus == (counts{}) && p.minus == (counts{}), "insufficient parents")
	leaves := y[0][0]
	for a := 1; a <= width; a++ {
		leaves += y[0][a] + y[a][0]
	}
	return leaves, cost
}

func main() {
	g, root := reference(width, num, den)
	_, nine := reference(width-1, 3, 1)
	free, rare, paid := moves(&g)
	dp := shortest(rare, paid)
	first := root.leaves
	last := first + 168*free.growth
	check(first == 981820 && root.cost == 1327586 && last == 1012228, "reference interval")
	nineLB := 4*first - (3*nine.leaves - nine.cost) - 1
	check(nineLB > 3000000, "width nine not excluded")
	var hist [4]int
	maxGap, argMax, atMax, atMillion := -1, 0, 0, 0
	for d := first; d <= last; d++ {
		p, gap := witness(&dp, free, rare, d-first)
		l, c := realize(&g, p)
		check(p.trim == 0 && l == d, "leaf count")
		check(den*(c-root.cost)-num*(d-first) == gap, "unmatched lower bound")
		s := d - 1 + c
		check(s <= 3000000, "split budget")
		hist[gap/den]++
		if gap > maxGap {
			maxGap, argMax, atMax = gap, d, s
		}
		if d == 1000000 {
			atMillion = s
		}
	}
	fmt.Println("w,degree,first_d,last_d,checked,extra0,extra1,extra2,extra3,max_gap181,argmax_d,splits_at_argmax,splits_at_million,lower_w9")
	fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
		width, 82, first, last, last-first+1, hist[0], hist[1], hist[2], hist[3],
		maxGap, argMax, atMax, atMillion, nineLB)
}
