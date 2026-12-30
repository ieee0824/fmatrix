// Command lower certifies lower bounds for binary merge trees on the full
// subset-intersection matrix A[X,Y] = F(popcount(X & Y)). F is injective
// and nonzero. The costs count additions, excluding products at the leaves.
// The certificate applies to all leaf orders and full binary tree shapes
// with sharing by exact equality of restricted columns.
//
//	go run ./tools/mergecheck/lower
//	go run ./tools/mergecheck/lower -max 12 -check
//
// The tree_lower_adds column is a proved integer lower bound, not a claim
// that an optimal tree has that cost. The last two columns are attainable.
package main

import (
	"flag"
	"fmt"
	"math/bits"
	"os"
)

// At d <= 12 even 4*m*(m-1) + 4*d*d*m is below infinity.
// Cost and profile arithmetic fit in an int on 32-bit Go targets.
const (
	maxDimension = 12
	scale        = 4
	checkLimit   = 4
	infinity     = 1 << 29
)

type profile [scale*maxDimension + 1]int

type table struct {
	// top[u] bounds the sum of Hamming weights of any u nonempty
	// labels in a family of this exact rank and active coordinate count.
	top []int
	// lower[t][z][i] bounds scale*T - i*W from below. T is the
	// addition cost for the t leaves, W their total Hamming weight,
	// and z is 1 if the empty input label is present.
	lower [][2]profile
	// Before allowing either rank or active count to decrease. This
	// stronger entry is needed when a child spans its parent's row space.
	exact [][2]profile
}

// The first two indices are upper bounds on the real row rank and the
// number of active coordinates. Only entries 1 <= rank <= active exist.
type certificate [maxDimension + 1][maxDimension + 1]*table

// Choose a column of maximum frequency on the subset in question and
// extend it to a basis. Outside this basis each nonzero column contributes
// at most that frequency. The projected labels are distinct, so sum the
// largest u weights popcount(x) + (active-rank)*x[0] over the basis cube.
func topWeights(rank, active int) []int {
	n := 1 << rank
	var count [maxDimension + 1]int
	for x := 0; x < n; x++ {
		w := bits.OnesCount(uint(x)) + (active-rank)*(x&1)
		count[w]++
	}
	top := make([]int, n+1)
	k := 0
	for w := active; w >= 0; w-- {
		for j := 0; j < count[w]; j++ {
			top[k+1] = top[k] + w
			k++
		}
	}
	return top
}

// A, B, V bound the left, right and total weights. For child slopes
// j >= k, both <= i, the lower bound on the parent is
//
//	price - i*V + left[j] + j*(V-B) + right[k] + k*B.
//
// Indeed the two subtracted weight terms are bounded above by
// (i-j)*V + (j-k)*B. For k >= j, exchange the two children.
// Take the maximum over slopes for this split before minimizing over
// possible splits. Prefix maxima allow one pass over the slopes.
func relax(dst, left, right *profile, last, price, a, b, v int) {
	leftMax, rightMax, best := 0, 0, 0
	for i := 0; i <= last; i++ {
		x, y := left[i], right[i]
		if z := x + i*a; z > leftMax {
			leftMax = z
		}
		if z := y + i*b; z > rightMax {
			rightMax = z
		}
		if z := x + i*(v-b) + rightMax; z > best {
			best = z
		}
		if z := y + i*(v-a) + leftMax; z > best {
			best = z
		}
		if z := price - i*v + best; z < dst[i] {
			dst[i] = z
		}
	}
}

// scale is a power of two. The objective scale*T-i*W is divisible by
// gcd(scale,i), so round up to that multiple, also for negative bounds.
func roundBound(x, i int) int {
	g := scale
	for i%g != 0 {
		g /= 2
	}
	return (x + g - 1) &^ (g - 1)
}

// For a full-rank child, every coordinate active on the parent remains
// active: a coordinate zero on the whole child span would also vanish on
// all parent labels. The other choice has rank at most rank-1. Keep the
// two choices separate until after the maximization over slopes.
func (c *certificate) children(rank, active, count, empty int) [2]*profile {
	same := c[rank][active]
	if count == 1 {
		return [2]*profile{&same.lower[1][empty]}
	}
	var choices [2]*profile
	if count-empty >= rank {
		choices[0] = &same.exact[count][empty]
	}
	if rank > 1 && count-empty < 1<<(rank-1) {
		choices[1] = &c[rank-1][active].lower[count][empty]
	}
	return choices
}

// Each exact rank r, active count h requires at least
// (2+h-r)*2^(r-1) distinct projected columns. The r independent
// coordinates give 2^r subset sums. Along each further nonzero column,
// at least 2^(r-1) lines meet those sums, by independence in the quotient.
// Translation adds at least one new point per line.
func build(d int) *certificate {
	c := new(certificate)
	last := scale * d
	for rank := 1; rank <= d; rank++ {
		n := 1 << rank
		for h := rank; h <= d; h++ {
			tab := &table{
				top:   topWeights(rank, h),
				lower: make([][2]profile, n+1),
				exact: make([][2]profile, n+1),
			}
			c[rank][h] = tab
			// A single empty label has cost and weight zero.
			for i := 0; i <= last; i++ {
				tab.lower[1][0][i] = -i * h
			}
			price := scale * (2 + h - rank) * (n / 2)
			for t := 2; t <= n; t++ {
				for z := 0; z <= 1; z++ {
					dst := &tab.lower[t][z]
					for i := 0; i <= last; i++ {
						dst[i] = infinity
					}
					if t-z >= n {
						// There are only n-1 nonzero basis patterns.
						continue
					}
					end := t / 2
					if z != 0 {
						// Put the empty label in the left child.
						// Its child need not be the smaller one.
						end = t - 1
					}
					for s := 1; s <= end; s++ {
						l := c.children(rank, h, s, z)
						r := c.children(rank, h, t-s, 0)
						for _, x := range l {
							if x == nil {
								continue
							}
							for _, y := range r {
								if y != nil {
									relax(dst, x, y, last, price, tab.top[s-z], tab.top[t-s], tab.top[t-z])
								}
							}
						}
					}

					// Include all families with a smaller rank or fewer
					// active coordinates. The exact-rank price above
					// must not be charged to these families.
					for i := 0; i <= last; i++ {
						x := roundBound(dst[i], i)
						tab.exact[t][z][i] = x
						if rank > 1 && t-z < n/2 {
							if y := c[rank-1][h].lower[t][z][i]; y < x {
								x = y
							}
						}
						if h > rank {
							if y := c[rank][h-1].lower[t][z][i]; y < x {
								x = y
							}
						}
						dst[i] = x
					}
				}
			}
		}
	}
	return c
}

// A full cube has total Hamming weight d*2^(d-1). Profiles for any
// smaller dimension are independent of the extra slopes computed here.
func (c *certificate) bound(d int) int {
	n := 1 << d
	i := scale * d
	return (c[d][d].lower[n][1][i] + i*d*(n/2)) / scale
}

func balanced(d int) int {
	return (1 << d) * d * (d + 3) / 4
}

// Independent small-instance oracle. Each bit of family selects a row
// of the full cube. Compute the real rank using integer elimination on
// at most 16 rows of four bits. No reduction modulo two is used.
func exactRank(family, d int) int {
	var a [1 << checkLimit][checkLimit]int
	n := 0
	for f := family; f != 0; f &= f - 1 {
		label := bits.TrailingZeros(uint(f))
		for j := 0; j < d; j++ {
			a[n][j] = (label >> j) & 1
		}
		n++
	}
	r := 0
	for j := 0; j < d; j++ {
		p := r
		for p < n && a[p][j] == 0 {
			p++
		}
		if p == n {
			continue
		}
		a[p], a[r] = a[r], a[p]
		for i := r + 1; i < n; i++ {
			x := a[i][j]
			if x == 0 {
				continue
			}
			for k := j; k < d; k++ {
				a[i][k] = a[r][j]*a[i][k] - x*a[r][k]
			}
		}
		r++
	}
	return r
}

func (c *certificate) checkSmall() error {
	families, inequalities := 0, 0
	for d := 1; d <= checkLimit; d++ {
		n := 1 << d
		var columns [1 << checkLimit]uint64
		// Intersection values 0..4 are distinct formal symbols.
		// Zero intersection also represents a nonzero coefficient.
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				columns[y] |= uint64(bits.OnesCount(uint(x&y))) << (3 * x)
			}
		}
		exact := make([]int, 1<<n)
		for f := 1; f < len(exact); f++ {
			rest := f & (f - 1)
			if rest == 0 {
				continue
			}
			families++
			var mask uint64
			active, weight := 0, 0
			for u := f; u != 0; u &= u - 1 {
				label := bits.TrailingZeros(uint(u))
				mask |= uint64(7) << (3 * label)
				active |= label
				weight += bits.OnesCount(uint(label))
			}
			q := 0
			for y := 0; y < n; y++ {
				duplicate := false
				for x := 0; x < y; x++ {
					if columns[x]&mask == columns[y]&mask {
						duplicate = true
						break
					}
				}
				if !duplicate {
					q++
				}
			}
			// Enumerate every unordered split once, forcing the
			// smallest label into the second child.
			best := infinity
			for u := rest; u != 0; u = (u - 1) & rest {
				if cost := exact[u] + exact[f^u]; cost < best {
					best = cost
				}
			}
			exact[f] = best + q

			r, h := exactRank(f, d), bits.OnesCount(uint(active))
			t, z := bits.OnesCount(uint(f)), f&1
			tab := c[r][h]
			if q < (2+h-r)*(1<<(r-1)) || weight > tab.top[t-z] {
				return fmt.Errorf("failed local inequality at d=%d family=%x rank=%d active=%d q=%d weight=%d",
					d, f, r, h, q, weight)
			}
			for i := 0; i <= scale*d; i++ {
				inequalities++
				lower := tab.exact[t][z][i]
				if tab.lower[t][z][i] > lower || lower > scale*exact[f]-i*weight {
					return fmt.Errorf("invalid certificate at d=%d family=%x slope=%d lower=%d exact=%d weight=%d",
						d, f, i, lower, exact[f], weight)
				}
			}
		}
		if cost := exact[len(exact)-1]; cost != balanced(d) || c.bound(d) > cost {
			return fmt.Errorf("full-cube mismatch at d=%d lower=%d exact=%d balanced=%d",
				d, c.bound(d), cost, balanced(d))
		}
	}
	fmt.Fprintf(os.Stderr, "verified d=1..%d: %d families with >=2 labels, %d slope inequalities\n",
		checkLimit, families, inequalities)
	return nil
}

func run() error {
	maxD := flag.Int("max", 10, "last dimension to print (1..12)")
	check := flag.Bool("check", false, "check every subfamily for d=1..4 by exhaustive tree DP")
	flag.Parse()
	if flag.NArg() != 0 || *maxD < 1 || *maxD > maxDimension {
		return fmt.Errorf("usage: lower [-max 1..%d] [-check]", maxDimension)
	}
	dim := *maxD
	if *check && dim < checkLimit {
		dim = checkLimit
	}
	c := build(dim)
	if *check {
		if err := c.checkSmall(); err != nil {
			return err
		}
	}

	if _, err := fmt.Println("d,m,tree_lower_adds,balanced_adds,zeta_adds"); err != nil {
		return err
	}
	for d := 1; d <= *maxD; d++ {
		m := 1 << d
		lower, upper := c.bound(d), balanced(d)
		if lower < m*d || lower > upper {
			return fmt.Errorf("inconsistent bounds at d=%d: %d..%d", d, lower, upper)
		}
		if _, err := fmt.Printf("%d,%d,%d,%d,%d\n", d, m, lower, upper, m*d); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
