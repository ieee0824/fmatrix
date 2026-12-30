// Command forwardbudget checks ordered hierarchy bounds. All quantities are
// structural addition ratios or planning costs. No multiplication is timed.
package main

import (
	"flag"
	"fmt"
	"math/bits"
	"os"
	"strings"
)

type measure struct {
	n, degree, p, a, b, w int
	cost                  int64
}

func inspect(u *tree) measure {
	m := len(u.kids)
	if m == 0 {
		return measure{n: 1, w: 1}
	}
	if m < 2 {
		panic("unary node")
	}
	v := measure{degree: m, p: 1, cost: extra(m)}
	prior := -1
	for i, kid := range u.kids {
		z := inspect(kid)
		left, right := 0, 0
		if i > 0 {
			left = 1
			v.w = maxInt(v.w, prior+z.b)
		}
		if i+1 < m {
			right = 1
		}
		// Before the next child, all earlier children except this one
		// have a full intervening sibling, worth one cover piece.
		prior = maxInt(z.a, v.a)
		v.a = maxInt(v.a, z.a+right)
		v.b = maxInt(v.b, z.b+left)
		v.w = maxInt(v.w, z.w)
		v.degree = maxInt(v.degree, z.degree)
		v.n += z.n
		v.cost += z.cost
		if z.p > 0 {
			v.p = maxInt(v.p, z.p+left+right)
		}
	}
	v.w = maxInt(v.w, maxInt(v.a, v.b))
	return v
}

func notation(u *tree) string {
	var buf strings.Builder
	var rec func(*tree)
	rec = func(t *tree) {
		if len(t.kids) == 0 {
			buf.WriteByte('.')
			return
		}
		buf.WriteByte('(')
		for _, child := range t.kids {
			rec(child)
		}
		buf.WriteByte(')')
	}
	rec(u)
	return buf.String()
}

func star(m int) *tree {
	if m == 1 {
		return branch()
	}
	t := &tree{kids: make([]*tree, m)}
	for i := range t.kids {
		t.kids[i] = branch()
	}
	return t
}

func pairCost(d int) int64 {
	return extra(d/2) + extra(d-d/2)
}

func endpoints(d, m int) *tree {
	t := star(m)
	k := d + 2 - m
	t.kids[0] = star(k / 2)
	t.kids[m-1] = star(k - k/2)
	return t
}

// Exact whenever the optimal ratio is below three. A nil witness here
// means only that this regime does not apply.
func belowThree(d, degree int, budget int64) (string, *tree) {
	if d <= degree && extra(d) <= budget {
		return "1", star(d)
	}
	if d <= 2*degree && pairCost(d) <= budget {
		return "2", endpoints(d, 2)
	}
	if d >= 5 && d <= 2*degree+1 && degree >= 3 && 2+pairCost(d-1) <= budget {
		return "5/2", endpoints(d, 3)
	}
	lo, hi := maxInt(4, d+2-2*degree), minInt(degree, d-2)
	f := func(m int) int64 { return extra(m) + pairCost(d+2-m) }
	if lo <= hi {
		for lo < hi {
			m := (lo + hi) / 2
			if f(m) <= f(m+1) {
				hi = m
			} else {
				lo = m + 1
			}
		}
		if f(lo) <= budget {
			return "13/5", endpoints(d, lo)
		}
	}
	return ">=3", nil
}

type input struct {
	d, degree, p, cover, saturation int
	budget                          int64
	tree                            bool
}

// Cap all inputs before multiplying them. The available DP budgets refer
// to the excess E, with the d-1 mandatory splits already subtracted.
func (q input) validate() error {
	switch {
	case q.d < 2 || q.d > maxLeaves:
		return fmt.Errorf("d must be between 2 and %d", maxLeaves)
	case q.degree < 2:
		return fmt.Errorf("degree must be at least 2")
	case q.budget < 0:
		return fmt.Errorf("extra must be nonnegative")
	case q.saturation < 0 || q.saturation > 64 || q.saturation == 1:
		return fmt.Errorf("saturation must be zero or between 2 and 64")
	case q.saturation != 0 && (q.p != 0 || q.cover != 0 || q.degree > maxLeaves):
		return fmt.Errorf("saturation requires degree <= %d and no joint caps", maxLeaves)
	case q.p < 0 || q.cover < 0 || (q.p == 0) != (q.cover == 0):
		return fmt.Errorf("give both positive p and cover caps, or neither")
	case q.p == 0:
		return nil
	case q.degree == 2:
		if q.p > 128 || q.cover > 128 {
			return fmt.Errorf("binary joint caps must be <= 128")
		}
	case q.d > 96 || q.p > 24 || q.cover > 24:
		return fmt.Errorf("joint DP requires d <= 96 and both caps <= 24")
	default:
		w, d := int64(q.cover), int64(q.d)
		if int64(q.p)*int64(minInt(q.d, q.degree))*w*w*w*w*d*d > 1<<28 {
			return fmt.Errorf("joint DP guard exceeded: p * min(degree,d) * cover^4 * d^2 > 2^28")
		}
	}
	return nil
}

func run(q input) error {
	if err := q.validate(); err != nil {
		return err
	}
	if q.saturation != 0 {
		return showSaturation(q.degree, q.saturation, q.tree)
	}
	d, degree, budget := q.d, minInt(q.d, q.degree), q.budget
	if budget > extra(d) {
		budget = extra(d)
	}
	c := certify(d, degree, budget)
	small, u := belowThree(d, degree, budget)
	if u == nil {
		u = c.witness(d)
	}
	v := inspect(u)
	if v.n != d || v.degree > degree || v.cost > budget || v.p > c.h+1 ||
		(v.p > c.h && len(u.kids) != 2) {
		return fmt.Errorf("witness failed structural checks: %+v", v)
	}
	fmt.Printf("d=%d degree=%d extra=%d\n", d, degree, q.budget)
	fmt.Printf("forward_lower=%d forward_upper_exclusive=%d below_three=%s\n", c.h, c.h+2, small)
	if degree == 2 {
		fmt.Printf("binary_optimum=%d\n", bits.Len(uint(d-1)))
	}
	fmt.Printf("witness_leaves=%d degree=%d extra=%d P=%d cover=%d\n", v.n, v.degree, v.cost, v.p, v.w)
	if q.tree {
		fmt.Println(notation(u))
	}
	if q.p != 0 {
		fee := impossible
		if degree == 2 {
			if binaryCapacity(d, q.p, q.cover) == d {
				fee = 0
			}
		} else {
			fee = jointCost(d, degree, q.p, q.cover)[d]
		}
		fmt.Printf("joint_P_cap=%d cover_cap=%d ", q.p, q.cover)
		if fee == impossible {
			fmt.Println("minimum_extra=impossible")
		} else {
			fmt.Printf("minimum_extra=%d within_budget=%t\n", fee, fee <= budget)
		}
	}
	return nil
}

func main() {
	var q input
	flag.IntVar(&q.d, "d", 7, "number of physical leaves")
	flag.IntVar(&q.degree, "degree", 3, "maximum children per node")
	flag.Int64Var(&q.budget, "extra", 6, "extra split budget above d-1")
	flag.IntVar(&q.p, "p", 0, "optional structural forward cap (also give -cover)")
	flag.IntVar(&q.cover, "cover", 0, "optional exact transpose cap (also give -p)")
	flag.IntVar(&q.saturation, "saturation", 0, "instead derive d and extra from a saturated transpose cap")
	flag.BoolVar(&q.tree, "tree", false, "show the ordered witness (. is one leaf)")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(q); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
