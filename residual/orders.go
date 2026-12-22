package residual

import "sync"

// All strict orders of subset sums in at most five variables. The
// determinant bound is for the representatives, not for the true counts.
// Only sorted representatives need to be stored, since all permutations
// of the coordinates are considered. See docs/WEIGHTS.md.
const maxClasses = 5

type direction [maxClasses]uint8
type orderKey [1 << maxClasses]uint8

var orderCount = [...]int{1, 1, 2, 12, 336, 61920}
var sortedOrders = [...]func() []direction{nil, cachedOrders(1), cachedOrders(2), cachedOrders(3), cachedOrders(4), cachedOrders(5)}

func cachedOrders(d int) func() []direction {
	return sync.OnceValue(func() []direction { return strictOrders(d) })
}

func strictOrders(d int) []direction {
	bound := [...]int{0, 1, 2, 5, 16, 55}[d]
	var sums [maxClasses + 1][1 << maxClasses]uint16
	var keys [maxClasses + 1]orderKey
	var weights direction
	var out []direction
	seen := make(map[orderKey]bool)
	// Insert one strictly larger weight at a time. Its inclusion or
	// exclusion gives two sorted lists of sums. Any collision is final.
	var grow func(depth, lo int)
	grow = func(depth, lo int) {
		if depth == d {
			if !seen[keys[d]] {
				seen[keys[d]] = true
				out = append(out, weights)
			}
			return
		}
		width := 1 << depth
		a, b := &sums[depth], &sums[depth+1]
		u, v := &keys[depth], &keys[depth+1]
	next:
		for z := lo; z <= bound-(d-depth-1); z++ {
			i, j := 0, 0
			for h := 0; h < 2*width; h++ {
				switch {
				case j == width || i < width && a[i] < a[j]+uint16(z):
					b[h], v[h] = a[i], u[i]
					i++
				case i == width || a[j]+uint16(z) < a[i]:
					b[h], v[h] = a[j]+uint16(z), u[j]|uint8(width)
					j++
				default:
					continue next
				}
			}
			weights[depth] = uint8(z)
			grow(depth+1, z+1)
		}
	}
	grow(0, 1)
	count := len(out)
	for i := 2; i <= d; i++ {
		count *= i
	}
	if count != orderCount[d] {
		panic("residual: inconsistent subset order count")
	}
	return out
}

// classes returns one coordinate per distinct column of the edge-label
// matrix on this side. A count independent of the tree can be ignored
// when choosing this side. The opposite side still sees its true value.
// nil indicates more than maxClasses or no variable cost.
func (g *graph) classes(other *graph) []int {
	rep := make([]int, 0, maxClasses)
	for t := range g.d {
		if g.lower[t] == g.upper[t] || other.upper[t] == 0 {
			continue
		}
		found := false
		for _, u := range rep {
			same := true
			for _, e := range g.edges {
				if (e.mask[t>>6]>>uint(t&63))&1 != (e.mask[u>>6]>>uint(u&63))&1 {
					same = false
					break
				}
			}
			if same {
				found = true
				break
			}
		}
		if !found {
			if len(rep) == maxClasses {
				return nil
			}
			rep = append(rep, t)
		}
	}
	return rep
}

func (b box) visitOrders(f func([]int64) bool) {
	d := len(b.rep)
	w := make([]int64, b.dim)
	var permute func(int) bool
	permute = func(i int) bool {
		if i == d {
			return f(w)
		}
		x := b.rep[i]
		for j := i; j < d; j++ {
			y := b.rep[j]
			w[x], w[y] = w[y], w[x]
			if permute(i + 1) {
				return true
			}
			w[x], w[y] = w[y], w[x]
		}
		return false
	}
	for _, entry := range sortedOrders[d]() {
		for j, x := range b.rep {
			w[x] = int64(entry[j])
		}
		if permute(0) {
			return
		}
	}
}
