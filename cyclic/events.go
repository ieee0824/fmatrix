package cyclic

// RunEvent is opaque storage for the batched cyclic product. Each
// record occupies 16 bytes on both 32- and 64-bit targets.
type RunEvent struct {
	key, n uint32
	weight int64
}

// An even key 2*t represents a prefix cut at t. An odd key 2*s+1
// represents a query ending at position s; at equality the cut sorts
// first because prefix membership is strict.
func (v RunEvent) cut() bool { return v.key&1 == 0 }

// The two halves are ordered by their reduced keys. Merge from the
// back, adding products for left cuts strictly larger than right
// queries. Such inversions are exactly the cross-quotient residuals.
func crossEvents(dst, x, y []RunEvent) int64 {
	var crossed, total int64
	i, j := len(x), len(y)
	for i > 0 && j > 0 {
		if x[i-1].key > y[j-1].key {
			i--
			v := x[i]
			if v.cut() {
				crossed += v.weight
			}
			dst[i+j] = v
		} else {
			j--
			v := y[j]
			if !v.cut() {
				total += crossed * v.weight
			}
			dst[i+j] = v
		}
	}
	if i > 0 {
		copy(dst, x[:i])
	} else {
		for k, w := range y[:j] {
			if !w.cut() {
				total += crossed * w.weight
			}
			dst[k] = w
		}
	}
	return total
}

func sortedEnd(v []RunEvent, i int) int {
	i++
	for i < len(v) && v[i-1].key <= v[i].key {
		i++
	}
	return i
}

// Each pass at least halves the number of ascending runs (rounded
// up). A quotient group is already ordered. When reducing m to a
// there are at most ceil(m/a) groups.
func orderEvents(v, tmp []RunEvent) ([]RunEvent, []RunEvent, int64) {
	var total int64
	for {
		mid := sortedEnd(v, 0)
		if mid >= len(v) {
			return v, tmp, total
		}
		lo := 0
		for {
			hi := sortedEnd(v, mid)
			total += crossEvents(tmp[lo:hi], v[lo:mid], v[mid:hi])
			if hi == len(v) {
				break
			}
			lo, mid = hi, sortedEnd(v, hi)
			if mid == len(v) {
				copy(tmp[lo:], v[lo:])
				break
			}
		}
		v, tmp = tmp, v
	}
}

// For the initial order only, x -> (a*x+b) mod m is a permutation and
// 0 <= x < m. Queries with the same key therefore also have the same n.
// When the key range fits in the second buffer, use it as a histogram
// to bound the initial ordering cost even for thousands of repeated cuts.
func initialOrder(v, tmp []RunEvent, m uint32) ([]RunEvent, []RunEvent) {
	if uint64(len(v)) < uint64(2*m) {
		sorted, free, _ := orderEvents(v, tmp)
		return sorted, free
	}
	table := tmp[:2*m]
	clear(table)
	for _, w := range v {
		u := &table[w.key]
		u.n = w.n
		u.weight += w.weight
	}
	n := 0
	for k, w := range table {
		if w.weight != 0 {
			w.key = uint32(k)
			v[n] = w
			n++
		}
	}
	return v[:n], tmp[:n]
}
