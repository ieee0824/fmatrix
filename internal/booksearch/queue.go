package booksearch

// At most one key per unordered pair of creation IDs. A score in [3,4096]
// needs 12 bits after subtracting 3. Both creation IDs fit in 10 bits.
// Larger keys take priority, hence inverted lexicographic order within ties.
func key(x, y, f int) uint32 {
	return uint32(f-3)<<20 | (^uint32(x)&1023)<<10 | (^uint32(y) & 1023)
}

func (w *Workspace) insert(v uint32, initial bool) {
	n := len(w.heap)
	if n == cap(w.heap) {
		// Cap the live buffer; no candidate list for the last new term
		// is needed. Grow only on panels where many pairs are frequent.
		const ceiling = (logical - 1) * (logical - 2) / 2
		a := make([]uint32, n, min(ceiling, max(1024, 2*n)))
		copy(a, w.heap)
		w.heap = a
	}
	w.heap = w.heap[:n+1]
	if !initial {
		for n > 0 {
			p := (n - 1) / 2
			if w.heap[p] >= v {
				break
			}
			w.heap[n] = w.heap[p]
			n = p
		}
	}
	w.heap[n] = v
}

// down replaces the key at i with a key no larger than its old upper bound.
// This also works on a not-yet-ordered root when heapifying from the leaves.
func (w *Workspace) down(i int, v uint32) {
	for {
		j := 2*i + 1
		if j >= len(w.heap) {
			break
		}
		if j+1 < len(w.heap) && w.heap[j+1] > w.heap[j] {
			j++
		}
		if v >= w.heap[j] {
			break
		}
		w.heap[i] = w.heap[j]
		i = j
	}
	w.heap[i] = v
}

func (w *Workspace) remove() {
	i := len(w.heap) - 1
	v := w.heap[i]
	w.heap = w.heap[:i]
	if i > 0 {
		w.down(0, v)
	}
}
