package orbit

// Prim only decreases exterior keys, initially the edges from zero.
// Each backwards step of cursor is charged to a decrease of at least
// that many units. Total movement is at most twice the sum of initial
// keys plus their maximum. Vertex zero is never inserted.
type sparseQueue struct {
	head   []int
	nodes  []sparseNode
	cursor int
}

type sparseNode struct{ prev, next, parent, cost int }

func (q *sparseQueue) init(root []int) {
	largest := 0
	for _, cost := range root {
		largest = max(largest, cost)
	}
	q.head = make([]int, largest+1)
	q.nodes = make([]sparseNode, len(root))
	q.cursor = 0
	for v := len(root) - 1; v > 0; v-- {
		q.insert(v, 0, root[v])
	}
}

func (q *sparseQueue) insert(v, parent, cost int) {
	front := q.head[cost]
	q.nodes[v] = sparseNode{next: front, parent: parent, cost: cost}
	if front != 0 {
		q.nodes[front].prev = v
	}
	q.head[cost] = v
	if cost < q.cursor {
		q.cursor = cost
	}
}

func (q *sparseQueue) unlink(v int) {
	a := q.nodes[v]
	if a.prev == 0 {
		q.head[a.cost] = a.next
	} else {
		q.nodes[a.prev].next = a.next
	}
	if a.next != 0 {
		q.nodes[a.next].prev = a.prev
	}
}

func (q *sparseQueue) decrease(v, parent, cost int) {
	q.unlink(v)
	q.insert(v, parent, cost)
}

func (q *sparseQueue) pop() edge {
	for q.head[q.cursor] == 0 {
		q.cursor++
	}
	v := q.head[q.cursor]
	q.unlink(v)
	q.nodes[v].cost = -1
	return edge{q.nodes[v].parent, v, q.cursor}
}
