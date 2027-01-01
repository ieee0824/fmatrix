package digitwork

import (
	"os"
	"sort"
	"testing"
)

// CARRY_ROWS.md §5, with three triples, one fixed integer check and
// K*L <= 2^24. These tests do not bound checks chosen from the input.
// A triple (p,q,r) has two effective weights |b*p-q| and |b*q-r|.
// Their signs and order do not matter on the full signed carry box.
const (
	frontierBase  = 103
	frontierWidth = 15
)

func frontierAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Each subset of j weights must give 16^j distinct sums on [0,15]^j.
func frontierMinSum(j int) int {
	return ((1 << (4 * j)) - 1) / frontierWidth
}

// For j weights with sum S and largest weight u, the variance of the
// uniform digit sum is 255*sum(w^2)/12 <= 255*u*S/12. Among 16^j distinct
// integers it is smallest on consecutive integers (compare all pairwise
// distances), so 16^(2j)-1 <= 255*u*S. At the bounds used here this forces
// 31*u > 15*S. Thus the other j-1 weights have digit span 15*(S-u) < 16*u.
// Their sums must be distinct modulo u: any collision has difference k*u
// with |k| <= 15 and can be cancelled by the digit on u.
func frontierLeadingWeight(t *testing.T, j, sumBound int) int {
	t.Helper()
	s := int64(sumBound)
	if 31*((int64(1)<<(8*j))-1) <= 255*15*s*s {
		t.Fatalf("variance bound insufficient for j=%d S=%d", j, sumBound)
	}
	return 1 << (4 * (j - 1))
}

// Largest cardinality of a subset of [0,span] avoiding distance d.
// In each residue class modulo d, adjacent positions cannot both occur.
func frontierAvoid(span, d int) int {
	if d == 0 {
		return 0 // The top weights already cancel each other.
	}
	n, rem := (span+1)/d, (span+1)%d
	return (d-rem)*((n+1)/2) + rem*((n+2)/2)
}

type frontierTop struct {
	u, free int // second-largest weight and remaining coefficient budget
}

func frontierTops(t *testing.T, k int) []frontierTop {
	t.Helper()
	const b = frontierBase
	budget := (1 << 24) / k
	var bases []int
	for base := 65; base <= 255; base += 2 {
		if k*(1+base+base*base) > (1<<24)-512 {
			continue
		}
		w := (k + base/2 - 4) / (base + 1)
		box := int64(1)
		for i := 0; i < 6; i++ {
			box *= int64(w + 1)
		}
		if box <= int64(1+w*(base+1)*budget) {
			if w != frontierWidth {
				t.Fatalf("K=%d b=%d unexpected carry box %d", k, base, w)
			}
			bases = append(bases, base)
		}
	}
	if len(bases) != 1 || bases[0] != b {
		t.Fatalf("K=%d surviving bases %v", k, bases)
	}

	sumBound := (b + 1) * budget
	vMin := frontierLeadingWeight(t, 6, sumBound)
	uMin := frontierLeadingWeight(t, 5, sumBound-vMin)
	slack := sumBound - frontierMinSum(6)
	// Each triple loses at least |p|+b|r| relative to (b+1) times
	// its cost. Consequently |b*p-q| <= b*slack+budget < vMin.
	// The largest weight is V=|b*q-r|. Negate its triple to make q>=0.
	rMax := slack / b
	qMin := (vMin - rMax + b - 1) / b
	if b*slack+budget >= vMin || b*qMin <= rMax {
		t.Fatalf("K=%d cannot force the largest weight to be b*q-r", k)
	}
	// If the partner A=|b*p-q| is not second, the weight sum is at
	// least vMin+uMin+A+minSum(3). The loss of this triple alone is
	// at least q-A, forcing sumBound >= vMin+uMin+q+minSum(3).
	// Also A>=uMin>q, so taking p positive would lose at least 2*q.
	// Write p below for the magnitude of the negative coefficient.
	if vMin+uMin+qMin+frontierMinSum(3) <= sumBound ||
		uMin <= budget || 2*qMin <= slack {
		t.Fatalf("K=%d cannot force the second weight to be b*|p|+q", k)
	}

	minFree := (frontierMinSum(4) + b) / (b + 1)
	var tops []frontierTop
	for q := qMin; q <= budget-minFree; q++ {
		for p := (uMin - q + b - 1) / b; p+q <= budget-minFree; p++ {
			u := b*p + q
			for r := -rMax; r <= rMax; r++ {
				v := b*q - r
				free := budget - p - q - frontierAbs(r)
				if v < vMin || free < minFree {
					continue
				}
				// The other four weights give 65536 distinct sums.
				// Neither U nor |V-15U| can occur as their distance.
				span := 15 * (b + 1) * free
				if frontierAvoid(span, u) >= 65536 &&
					frontierAvoid(span, frontierAbs(v-15*u)) >= 65536 {
					tops = append(tops, frontierTop{u, free})
				}
			}
		}
	}
	return tops
}

func TestCarryFrontierDistances(t *testing.T) {
	// Check the path bound independently on small intervals, including
	// the case d > span in which every point can be selected.
	for span := 0; span <= 10; span++ {
		for d := 1; d <= span+2; d++ {
			best := 0
			for mask := 0; mask < 1<<(span+1); mask++ {
				if mask&(mask>>d) != 0 {
					continue
				}
				size := 0
				for v := mask; v != 0; v &= v - 1 {
					size++
				}
				best = max(best, size)
			}
			if got := frontierAvoid(span, d); got != best {
				t.Fatalf("span=%d d=%d got %d want %d", span, d, got, best)
			}
		}
	}
	for i, want := range []int{674, 324, 121, 16, 0, 0} {
		k := 1554 + i
		got := frontierTops(t, k)
		if len(got) != want {
			t.Fatalf("K=%d top triples: got %d want %d", k, len(got), want)
		}
		t.Logf("K=%d remaining top triples=%d", k, len(got))
	}
}

type frontierPair struct {
	x, y, square int
}

// Enumerate every possible pair at each exact cost. A common sign change
// permits q>=0. A pair cancels internally iff max(x,y)/gcd(x,y) <= 15.
func frontierPairs(limit int) [][]frontierPair {
	groups := make([][]frontierPair, limit+1)
	for cost := 1; cost <= limit; cost++ {
		seen := make(map[[2]int]bool)
		for p := -cost; p <= cost; p++ {
			for q := 0; q <= cost-frontierAbs(p); q++ {
				h := cost - frontierAbs(p) - q
				for _, r := range [2]int{-h, h} {
					x := frontierAbs(frontierBase*p - q)
					y := frontierAbs(frontierBase*q - r)
					if x < y {
						x, y = y, x
					}
					key := [2]int{x, y}
					if y == 0 || seen[key] {
						continue
					}
					seen[key] = true
					a, b := x, y
					for b != 0 {
						a, b = b, a%b
					}
					if x > 15*a {
						groups[cost] = append(groups[cost], frontierPair{x, y, x*x + y*y})
					}
				}
			}
		}
		row := groups[cost]
		sort.Slice(row, func(i, j int) bool { return row[i].square > row[j].square })
	}
	return groups
}

// mark holds absolute signed sums of the first pair. At target zero the
// second pair must contribute a nonzero digit vector. Symmetry then lets
// us inspect just one of the two possible signs.
func (s frontierPair) hits(mark []int, stamp, target int) bool {
	start := -15
	if target == 0 {
		start = 0
	}
	for i := start; i <= 15; i++ {
		first := -15
		if target == 0 && i == 0 {
			first = 1
		}
		for j := first; j <= 15; j++ {
			if mark[frontierAbs(target+i*s.x+j*s.y)] == stamp {
				return true
			}
		}
	}
	return false
}

func TestCarryFrontierWitness(t *testing.T) {
	// Cost 52: (-3,45,1) and (-1,2,0). The four lower weights alone
	// are feasible. Cross-check the signed-difference test against the
	// actual set of all 16^4 nonnegative sums, without using its pruning.
	weights := [...]int{4634, 354, 206, 105}
	present := make([]bool, 15*(4634+354+206+105)+1)
	for code := 0; code < 65536; code++ {
		sum := 0
		for j, w := range weights {
			sum += ((code >> (4 * j)) & 15) * w
		}
		if present[sum] {
			t.Fatalf("duplicate sum %d", sum)
		}
		present[sum] = true
	}
	mark := make([]int, len(present)+15*(206+105))
	for i := -15; i <= 15; i++ {
		for j := -15; j <= 15; j++ {
			mark[frontierAbs(4634*i+354*j)] = 1
		}
	}
	s := frontierPair{x: 206, y: 105}
	for _, d := range []int{0, 1, 65598, 65605, len(present) - 2, len(present) - 1} {
		want := false
		for i := 0; d != 0 && i+d < len(present); i++ {
			if present[i] && present[i+d] {
				want = true
				break
			}
		}
		if got := s.hits(mark, 1, d); got != want {
			t.Fatalf("distance %d got %t want %t", d, got, want)
		}
	}
}

func TestCarryFrontierFull(t *testing.T) {
	if testing.Short() || os.Getenv("FMATRIX_CHECK_FRONTIER") != "1" {
		t.Skip("set FMATRIX_CHECK_FRONTIER=1 to exhaust the four remaining weights")
	}
	// All six K have the same surviving base and carry box. K=1554
	// permits the largest cost. It suffices to force a collision involving
	// U alone, so for a common U we retain the largest remaining budget.
	byU := make(map[int]int)
	limit, maxU := 0, 0
	for _, top := range frontierTops(t, 1554) {
		byU[top.u] = max(byU[top.u], top.free)
		limit, maxU = max(limit, top.free), max(maxU, top.u)
	}
	if limit != 67 {
		t.Fatalf("remaining budget %d want 67", limit)
	}
	groups := frontierPairs(limit)
	maxSquare := make([]int, limit+1)
	for i := 1; i <= limit; i++ {
		maxSquare[i] = maxSquare[i-1]
		if len(groups[i]) > 0 {
			maxSquare[i] = max(maxSquare[i], groups[i][0].square)
		}
	}
	const minSquare = ((1 << 32) - 1) / 255 // variance bound for four weights
	mark := make([]int, maxU+15*(frontierBase+1)*limit+1)
	stamp, tested, valid, least := 0, 0, 0, limit+1
	for cost, row := range groups {
		other := min(cost, limit-cost)
		for _, a := range row {
			if a.square+maxSquare[other] < minSquare {
				break
			}
			stamp++
			for i := 0; i <= 15; i++ {
				for j := -15; j <= 15; j++ {
					mark[frontierAbs(i*a.x+j*a.y)] = stamp
				}
			}
			for c := 1; c <= other; c++ {
				for _, s := range groups[c] {
					if a.square+s.square < minSquare {
						break
					}
					sum := a.x + a.y + s.x + s.y
					largest := max(a.x, s.x)
					if sum < frontierMinSum(4) ||
						(largest < 4096 && 15*(sum-largest) < 16*largest) {
						continue
					}
					tested++
					if s.hits(mark, stamp, 0) {
						continue
					}
					valid++
					least = min(least, cost+c)
					for u, free := range byU {
						if cost+c <= free && !s.hits(mark, stamp, u) {
							t.Fatalf("not excluded: U=%d budget=%d pairs=%v,%v", u, free, a, s)
						}
					}
				}
			}
		}
	}
	if tested != 19569840 || valid != 11880 || least != 52 {
		t.Fatalf("tested=%d collision-free lower pairs=%d minimum cost=%d", tested, valid, least)
	}
	t.Logf("checked %d combinations, %d survived internally, all collide with U", tested, valid)
}
