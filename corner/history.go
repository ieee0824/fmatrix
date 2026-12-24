package corner

// history is a partially persistent singly linked list. A snapshot is
// just its head and a nonzero version. Only the newest version is
// editable. Each node has room for one change to its next pointer.
type history []historyNode

type historyNode struct {
	item, next, replacement int
	changed                 uint32
}

func (n *historyNode) then(version uint32) int {
	if n.changed != 0 && n.changed <= version {
		return n.replacement
	}
	return n.next
}

// Current and previous use owner IDs. Only these auxiliary arrays and
// the latest head are mutable. There is at most one item per owner.
type listBuilder struct {
	nodes             history
	head              int
	current, previous []int
	owner             []int
}

func newBuilder(owners int, owner []int) listBuilder {
	return listBuilder{
		nodes:   make(history, 1, 1+2*len(owner)),
		current: make([]int, owners), previous: make([]int, owners), owner: owner,
	}
}

// A live node has at most one incoming link. Copying a full node
// consumes its change slot and propagates one fix to its predecessor.
// Each unlink creates at most one new filled slot in the live list,
// so at most one node is copied per unlink, amortized.
func (b *listBuilder) replace(owner, tail int, version uint32) {
	for owner >= 0 {
		link := &b.nodes[b.current[owner]]
		if link.changed == 0 || link.changed == version {
			link.changed, link.replacement = version, tail
			return
		}
		clone := historyNode{item: link.item, next: tail}
		tail = len(b.nodes)
		b.nodes = append(b.nodes, clone)
		b.current[owner] = tail
		owner = b.previous[owner]
	}
	b.head = tail
}

func (b *listBuilder) erase(owner int, version uint32) {
	idx := b.current[owner]
	if idx == 0 {
		return
	}
	next, prev := b.nodes[idx].then(version), b.previous[owner]
	if next != 0 {
		b.previous[b.owner[b.nodes[next].item]] = prev
	}
	b.current[owner] = 0
	b.replace(prev, next, version)
}

func (b *listBuilder) removeItem(item int, version uint32) {
	o := b.owner[item]
	if id := b.current[o]; id != 0 && b.nodes[id].item == item {
		b.erase(o, version)
	}
}

func (b *listBuilder) insert(item int, version uint32) {
	o := b.owner[item]
	b.erase(o, version)
	if b.head != 0 {
		b.previous[b.owner[b.nodes[b.head].item]] = o
	}
	b.previous[o] = -1
	b.current[o] = len(b.nodes)
	b.nodes = append(b.nodes, historyNode{item: item, next: b.head})
	b.head = b.current[o]
}
