package factorgrid

// Fall back to a fixed number of linear passes when the distinct-value
// lists grow long. Different cells must use the same ordering, but the
// ordering need not be numerical. Canonical pairs are sufficient.
type buckets struct {
	ratios   []fraction
	src, dst []int
}

func (b *buckets) radix(v view, row int, codes, head, link []int, list []value) []value {
	n := v.cols
	if len(b.src) == 0 {
		b.ratios = make([]fraction, n)
		b.src, b.dst = make([]int, n), make([]int, n)
	}
	var mask [2]uint64
	for y := range n {
		r := v.ratio(row, y)
		k := gcd(r.p, r.q)
		r.p /= k
		r.q /= k
		b.ratios[y] = r
		b.src[y] = y
		mask[0] |= r.p ^ b.ratios[0].p
		mask[1] |= r.q ^ b.ratios[0].q
	}
	for pass, m := range mask {
		for shift := 0; m != 0; shift += 8 {
			x := byte(m)
			m >>= 8
			if x == 0 {
				continue
			}
			var off [256]int
			key := func(y int) byte {
				r := b.ratios[y]
				if pass == 0 {
					return byte(r.p >> shift)
				}
				return byte(r.q >> shift)
			}
			for _, y := range b.src {
				off[key(y)]++
			}
			next := 0
			for i, c := range off {
				off[i], next = next, next+c
			}
			for _, y := range b.src {
				k := key(y)
				b.dst[off[k]] = y
				off[k]++
			}
			b.src, b.dst = b.dst, b.src
		}
	}
	for i := range head {
		head[i] = -1
	}
	list = list[:0]
	for _, y := range b.src {
		h := &head[codes[y]]
		if *h < 0 || list[*h].r != b.ratios[y] {
			list = append(list, value{r: b.ratios[y], next: *h})
			*h = len(list) - 1
		}
		link[y] = *h
	}
	return list
}

// Linked insertion usually wins when several observations have
// already been made, since it needs no GCDs and very little state.
func (b *buckets) sets(v view, row int, codes, head, link []int, list []value) []value {
	for j := range head {
		head[j] = -1
	}
	left := 8 * v.cols
	list = list[:0]
	for y, cell := range codes {
		r := v.ratio(row, y)
		slot := &head[cell]
		for *slot >= 0 && list[*slot].r.cmp(r) < 0 {
			left--
			if left == 0 {
				return b.radix(v, row, codes, head, link, list)
			}
			slot = &list[*slot].next
		}
		if *slot < 0 || list[*slot].r.cmp(r) != 0 {
			// The slice starts with capacity v.cols. No append
			// can move it while slot points to a list node.
			list = append(list, value{r: r, next: *slot})
			*slot = len(list) - 1
		}
		link[y] = *slot
	}
	return list
}
