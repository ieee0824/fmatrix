//go:build !armprobe || translateprobe

package indexpanel

import "slices"

// Each symbol is a signed difference between rows step positions apart.
// The first pair of words gives the gained columns, the second the lost
// columns. Distinct separators prevent matching past a text boundary.
type shiftMask [2]uint64
type shiftDiff [4]uint64

func shiftSymbols(x []shiftMask, step int, signed bool) ([]int32, int) {
	h := len(x) - step + 1
	copies, streams := 1, 1
	if signed {
		copies, streams = 2, 4
	}
	keys := make([]shiftDiff, copies*h)
	for i := 0; i < h-1; i++ {
		a, b := x[i], x[i+step]
		v := shiftDiff{b[0] &^ a[0], b[1] &^ a[1], a[0] &^ b[0], a[1] &^ b[1]}
		keys[i] = v
		if signed {
			keys[i+h] = shiftDiff{v[2], v[3], v[0], v[1]}
		}
	}
	ids := make([]int32, 0, copies*(h-1))
	for i := range keys {
		if (i+1)%h != 0 {
			ids = append(ids, int32(i))
		}
	}
	slices.SortFunc(ids, func(i, j int32) int {
		a, b := keys[i], keys[j]
		for k := range a {
			if a[k] < b[k] {
				return -1
			}
			if a[k] > b[k] {
				return 1
			}
		}
		return 0
	})
	data := make([]int32, streams*h)
	for i := 1; i <= streams; i++ {
		data[i*h-1] = int32(i)
	}
	rank := streams
	for i, j := range ids {
		if i == 0 || keys[j] != keys[ids[i-1]] {
			rank++
		}
		data[j] = int32(rank)
	}
	if signed {
		for i := 0; i < h-1; i++ {
			// Reversal changes the sign of adjacent differences.
			data[2*h+i] = data[2*h-2-i] // forward output = constant + reverse parent
			data[3*h+i] = data[h-2-i]   // forward output = constant - reverse parent
		}
	}
	return data, rank
}

// Stable radix doubling on a dense positive alphabet. Rank 0 belongs
// to the empty suffix only. Return LCP with the previous suffix in SA
// order, and two scratch arrays for the tree passes.
func shiftOrder(data []int32, classes int) (sa, lcp, queue, path []int32) {
	n := len(data)
	tmp := make([]int32, 4*n+1)
	sa = tmp[:n:n]
	queue = tmp[n : 2*n : 2*n]
	path = tmp[2*n : 3*n : 3*n]
	bucket := tmp[3*n:]
	order := func(rank []int32) {
		clear(bucket[:classes+1])
		for _, v := range rank {
			bucket[v]++
		}
		var u int32
		for i := 1; i <= classes; i++ {
			c := bucket[i]
			bucket[i] = u
			u += c
		}
		for _, x := range queue {
			c := rank[x]
			sa[bucket[c]] = x
			bucket[c]++
		}
	}
	for i := range queue {
		queue[i] = int32(i)
	}
	order(data)
	copy(path, data)
	for width := 1; classes < n; width *= 2 {
		count := 0
		for i := n - width; i < n; i++ {
			queue[count] = int32(i)
			count++
		}
		for _, x := range sa {
			if int(x) >= width {
				queue[count] = x - int32(width)
				count++
			}
		}
		order(path)
		classes = 0
		var a, b int32
		for _, x := range sa {
			c := path[x]
			d := int32(0)
			if int(x)+width < n {
				d = path[int(x)+width]
			}
			if a != c || b != d {
				classes++
				a, b = c, d
			}
			queue[x] = int32(classes)
		}
		path, queue = queue, path
	}
	lcp = bucket[:n]
	lcp[0] = 0
	common := 0
	for i, r := range path {
		if r == 1 {
			common = 0
			continue
		}
		j := int(sa[r-2])
		for i+common < n && j+common < n && data[i+common] == data[j+common] {
			common++
		}
		lcp[r-1] = int32(common)
		if common != 0 {
			common--
		}
	}
	return
}

// A node splits suffix ranks i−1 and i. A negative child −r−1 is the
// leaf at rank r. The earliest source of each direction is stored as
// twice its first row, plus one when its output must be subtracted.
type shiftNode struct {
	left, right      int32
	forward, reverse int32
}

const noShift = int32(1 << 28)

type shiftMatch struct {
	from, length uint16
	flags        byte
}

const (
	shiftSubtract byte = 1
	shiftReverse  byte = 2
)

func shiftTree(sa, lcp, buf []int32, m, h int) ([]shiftNode, int32) {
	tree := make([]shiftNode, len(sa))
	stack := buf[:0]
	for j := 1; j < len(sa); j++ {
		i := int32(j)
		left := -i
		for len(stack) > 0 && lcp[stack[len(stack)-1]] >= lcp[i] {
			left = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
		}
		tree[i].left, tree[i].right = left, -i-1
		if len(stack) > 0 {
			tree[stack[len(stack)-1]].right = i
		}
		stack = append(stack, i)
	}
	root := stack[0]
	order := append(buf[:0], root)
	for i := 0; i < len(order); i++ {
		v := &tree[order[i]]
		if v.left > 0 {
			order = append(order, v.left)
		}
		if v.right > 0 {
			order = append(order, v.right)
		}
	}
	get := func(node int32) (int32, int32) {
		if node > 0 {
			return tree[node].forward, tree[node].reverse
		}
		x := int(sa[-node-1])
		stream, pos := x/h, x%h
		if pos == h-1 {
			return noShift, noShift
		}
		if stream < 2 {
			return int32(2*pos + stream), noShift
		}
		return noShift, int32(2*(m-1-pos) + (stream & 1))
	}
	for j := len(order) - 1; j >= 0; j-- {
		v := &tree[order[j]]
		f, r := get(v.left)
		a, b := get(v.right)
		v.forward, v.reverse = min(a, f), min(b, r)
	}
	return tree, root
}

// Every suffix in this subtree matches at least d adjacent differences.
// For a target at t we can use d+step rows exactly when some forward
// parent starts by t-(d+step) or a reverse parent starts strictly before
// t. Both earliest positions and d are nondecreasing on a root/leaf path.
func shiftLongest(t, step int, path, lcp []int32, tree []shiftNode) shiftMatch {
	lo, hi := 0, len(path)
	for lo < hi {
		k := (lo + hi) / 2
		id := path[k]
		v := &tree[id]
		if int(v.forward>>1)+int(lcp[id])+step <= t || int(v.reverse>>1) < t {
			lo = k + 1
		} else {
			hi = k
		}
	}
	var best shiftMatch
	if lo > 0 {
		id := path[lo-1]
		if lcp[id] > 0 {
			n := int(lcp[id]) + step
			v := &tree[id]
			if int(v.forward>>1)+n <= t {
				best = shiftMatch{uint16(v.forward >> 1), uint16(n), byte(v.forward & 1)}
			} else {
				best = shiftMatch{uint16(v.reverse >> 1), uint16(n), shiftReverse | byte(v.reverse&1)}
			}
		}
	}
	// A forward occurrence may fit only part of the next edge. Its
	// remaining capacity bounds every deeper (and hence later) source.
	if lo < len(path) {
		f := tree[path[lo]].forward
		if n := t - int(f>>1); n > step && n > int(best.length) {
			best = shiftMatch{uint16(f >> 1), uint16(n), byte(f & 1)}
		}
	}
	return best
}

// Exact longest earlier, nonoverlapping row matches at all positions.
// step=2 allows different translations on even and odd offsets. This
// search is O(m log m) in time and O(m) in temporary words. The depth
// of the LCP tree can be linear, so both walks are iterative.
func shiftMatches(x []shiftMask, step int, signed bool) []shiftMatch {
	return shiftIndexed(x, step, signed, nil)
}

func shiftIndexed(x []shiftMask, step int, signed bool, prices *priceIndex) []shiftMatch {
	m := len(x)
	out := make([]shiftMatch, m)
	if m < 2*(step+1) {
		return out
	}
	h := m - step + 1
	symbols, size := shiftSymbols(x, step, signed)
	sa, lcp, buf, path := shiftOrder(symbols, size)
	if prices != nil {
		prices.collect(sa, lcp, m, h)
	}
	tree, v := shiftTree(sa, lcp, buf, m, h)
	path = path[:0]
	for {
		for v > 0 {
			path = append(path, v)
			v = tree[v].left
		}
		t := int(sa[-v-1])
		if t < h-1 {
			out[t] = shiftLongest(t, step, path, lcp, tree)
		}
		for len(path) > 0 && tree[path[len(path)-1]].right == v {
			v = path[len(path)-1]
			path = path[:len(path)-1]
		}
		if len(path) == 0 {
			break
		}
		v = tree[path[len(path)-1]].right
	}
	return out
}
