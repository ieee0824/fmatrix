package factorgrid

// Every internal node has a unique split position. A higher rank
// precedes all descendants. For consecutive nonzeros in a physical
// row, the maximum rank in their gap identifies the separating gate.
type trainNode struct {
	l, t, r int
	price   int64
}

func (z *trainSweep) replay(split []int, fee uint32, record func(trainNode)) int64 {
	d := z.d
	nodes := make([]trainNode, d)
	keys := make([]int, d)
	count := d
	var walk func(l, r int)
	walk = func(l, r int) {
		if l+1 == r {
			return
		}
		t := split[l*d+r-1]
		count--
		keys[t] = count
		nodes[count] = trainNode{l: l, t: t, r: r}
		walk(l, t)
		walk(t, r)
	}
	walk(0, d)
	rmq := newMergeMax(keys)
	// The stack is the Cartesian tree of the gaps in one row. Its
	// interval can skip empty subtrees of the common tree, but the
	// leftmost and rightmost physical sites determine the same sum.
	type pending struct{ key, start, mid int }
	stack := make([]pending, 0, d)
	pop := func(end int) int {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		node := &nodes[top.key]
		if node.l <= z.sites[end].f {
			node.price += int64(fee)
			for i := 0; i < len(z.prefix); i += len(z.sites) {
				v := z.prefix[i:]
				a, b, c := v[top.start].value, v[top.mid].value, v[end].value
				if a != b && b != c {
					node.price += 3
				} else if a != c {
					node.price++
				}
			}
		}
		return top.start
	}
	for j, p := range z.sites {
		if p.lo == 0 {
			continue
		}
		if p.hi == d {
			for len(stack) > 0 {
				pop(j)
			}
			continue
		}
		key := rmq.get(p.lo, p.hi+1)
		beg := j - 1
		for len(stack) > 0 && stack[len(stack)-1].key < key {
			// The prefix at j includes the last term of the left
			// subtree. It is also the boundary before the next term.
			beg = pop(j)
		}
		stack = append(stack, pending{key, beg, j})
	}
	var total int64
	for _, q := range nodes[1:] {
		total += q.price
		record(q)
	}
	return total
}
