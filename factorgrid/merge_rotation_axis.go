package factorgrid

type rotationAxis struct {
	nodes, labels, zero    []int
	order, tmp, link, keys []int
	tau                    mergeMax
}

func rotateSize[T any](a []T, n int) []T {
	if cap(a) < n {
		return make([]T, n)
	}
	return a[:n]
}

func (z *rotationAxis) project(a *rotationArena, pairs []rotationPair, left bool) {
	g := len(pairs)
	n := len(z.nodes)
	z.labels = rotateSize(z.labels, g*n)
	z.zero = rotateSize(z.zero, g)
	for h, p := range pairs {
		x := p.x
		if !left {
			x = p.y
		}
		z.zero[h] = n
		for i, k := range z.nodes {
			z.labels[g*i+h] = x
			if x == 0 && i < z.zero[h] {
				z.zero[h] = i
			}
			if i+1 < n {
				u, v := a.split(x, k)
				if left {
					x = v
				} else {
					x = u
				}
			}
		}
	}
}

// Stable bucketing at progressively coarser projections keeps every
// earlier equality class contiguous. The first depth of equality at
// two ranks is the maximum adjacent depth between them.
func (z *rotationAxis) sort(a *rotationArena) {
	g := len(z.zero)
	z.order = rotateSize(z.order, g)
	z.tmp = rotateSize(z.tmp, g)
	z.link = rotateSize(z.link, g)
	for i := range g {
		z.order[i] = i
	}
	for i := range z.nodes {
		labels := z.labels[i*g : (i+1)*g]
		z.keys = z.keys[:0]
		for j := g - 1; j >= 0; j-- {
			h := z.order[j]
			v := &a.wires[labels[h]]
			if v.head == 0 {
				z.keys = append(z.keys, labels[h])
			}
			z.link[h] = v.head
			v.head = h + 1
		}
		r := 0
		for _, x := range z.keys {
			v := &a.wires[x]
			for h := v.head; h != 0; h = z.link[h-1] {
				z.tmp[r] = h - 1
				r++
			}
			v.head = 0
		}
		z.tmp, z.order = z.order, z.tmp
	}
	if g <= 1 {
		z.tau = mergeMax{}
		return
	}
	for i := 0; i+1 < g; i++ {
		h, k := z.order[i], z.order[i+1]
		j := 0
		for j < len(z.nodes) && z.labels[j*g+h] != z.labels[j*g+k] {
			j++
		}
		z.tmp[i] = j
	}
	z.tau = newMergeMax(z.tmp[:g-1])
}
