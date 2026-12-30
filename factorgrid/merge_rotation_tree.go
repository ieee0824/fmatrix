package factorgrid

// A branch ID is its positive cut position. A leaf of rank i
// has ID -1-i. Zero is reserved for a missing link.
type rotationNode struct{ left, right int }
type rotationTree struct {
	nodes []rotationNode
	root  int
}

// Max Cartesian tree in one pass. Equal priorities can be used on
// disjoint subtrees. A leaf between the two cuts is the fallback
// when there was no intervening subtree.
func newRotationTree(seed []int) *rotationTree {
	a := &rotationTree{nodes: make([]rotationNode, len(seed)), root: -1}
	stack := make([]int, 0, len(seed))
	for k := 1; k < len(seed); k++ {
		l := -k
		for len(stack) > 0 && seed[stack[len(stack)-1]] < seed[k] {
			l = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
		}
		a.nodes[k] = rotationNode{l, -k - 1}
		if len(stack) == 0 {
			a.root = k
		} else {
			a.nodes[stack[len(stack)-1]].right = k
		}
		stack = append(stack, k)
	}
	return a
}

// A frozen pass order. Children can acquire new root IDs during
// the pass. Negative postorder numbers also index sparseForks.
func (a *rotationTree) schedule() ([]int, mergeMax) {
	d := len(a.nodes)
	if d < 2 {
		return nil, newMergeMax(make([]int, d))
	}
	post, prio := make([]int, d-1), make([]int, d)
	at := len(post)
	stack := []int{a.root}
	for len(stack) != 0 {
		k := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		at--
		post[at] = k
		prio[k] = at - (d - 2)
		v := a.nodes[k]
		if v.left > 0 {
			stack = append(stack, v.left)
		}
		if v.right > 0 {
			stack = append(stack, v.right)
		}
	}
	if at != 0 {
		panic("incomplete rotation tree")
	}
	return post, newMergeMax(prio)
}

// Starting on the left we follow the right spine, and vice versa.
// Retain the final unopened subtree, even when it is a leaf.
func (a *rotationTree) spine(dst []int, k int, left bool, reach int) []int {
	dst = append(dst[:0], k)
	for k > 0 && len(dst) <= reach {
		if left {
			k = a.nodes[k].right
		} else {
			k = a.nodes[k].left
		}
		dst = append(dst, k)
	}
	return dst
}
