package corner

// Each interval has at most one parent: the opposite interval covering
// its opening. A tie makes the left interval the parent. Its children
// are the opposite openings assigned to this interval. Among them,
// only the last can itself have children. Thus all parents in a
// component form a path, with the other vertices attached as leaves.
type linkedInterval struct {
	from, to   int32
	prev, next int
}

func linkIntervals(src []level, last []int) []linkedInterval {
	clear(last)
	out := make([]linkedInterval, len(src))
	for i := range src {
		x := &src[i]
		prev := last[x.owner] - 1
		out[i] = linkedInterval{x.from, x.to, prev, -1}
		if prev >= 0 {
			out[prev].next = i
		}
		last[x.owner] = i + 1
	}
	return out
}

func (x linkedInterval) containsStart(s int32, tie bool) bool {
	return (s > x.from || tie && s == x.from) && s < x.to
}

// A parent with only one child that also has children is optional
// in a vertex cover. All others can be chosen in an optimal cover.
// A chain of l consecutive optional parents saves ceil(l/2) centers.
type chainScore struct {
	optional, oddHead bool
	steps             int
}

// i is a center and j is its last child. Test whether i is optional
// and whether it heads an odd-length chain. Only a chain head walks
// the whole chain. All other tests take constant time.
func scoreCenter(a, b []linkedInterval, i, j int, tie bool) chainScore {
	prevB := b[j].prev
	if prevB >= 0 && a[i].containsStart(b[prevB].from, tie) {
		return chainScore{} // at least two children
	}
	nextA := a[i].next
	if nextA < 0 || a[nextA].from >= b[j].to {
		return chainScore{} // last parent in its component
	}
	out := chainScore{optional: true}
	if prevB >= 0 && b[prevB].to > a[i].from {
		// The parent of i has i as its last child. If i is its
		// only child, then the chain began earlier.
		prevA := a[i].prev
		if prevA < 0 || !b[prevB].containsStart(a[prevA].from, !tie) {
			return out
		}
	}
	for {
		out.steps++
		// The next center j starts before i ends, and its first
		// child is nextA. Subsequent ties at end points do not
		// connect intervals, even after gaps on either side.
		later := a[nextA].next
		if later >= 0 && a[later].from < b[j].to {
			break
		}
		nextB := b[j].next
		if nextB < 0 || b[nextB].from >= a[nextA].to {
			break
		}
		a, b = b, a
		j, nextA = nextA, nextB
	}
	out.oddHead = out.steps%2 != 0
	return out
}
