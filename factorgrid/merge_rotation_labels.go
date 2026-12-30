package factorgrid

// Users counts physical outputs at the branch where this symbol was
// formed. A wire merely passing through another branch needs no update.
// The last fields are scratch for disjoint passes over touched labels.
type rotationWire struct {
	first, last, cut, left, right, users int
	head, mark, hits, prev, until        int
}

type rotationArena struct {
	wires []rotationWire
	live  int
}

// Every atom includes its original coordinate. ID 0 denotes zero.
func newRotationArena(d int, e []mergeEntry, values []int) rotationArena {
	a := rotationArena{wires: make([]rotationWire, 1, 1+len(e))}
	prev, code := make([]int64, d), make([]int, d)
	for _, j := range linearOrder(len(e), func(i int) uint64 { return uint64(e[i].value) }) {
		v := e[j]
		if prev[v.leaf] != v.value {
			prev[v.leaf] = v.value
			code[v.leaf] = len(a.wires)
			a.wires = append(a.wires, rotationWire{first: v.leaf, last: v.leaf})
		}
		values[j] = code[v.leaf]
	}
	return a
}

func (a *rotationArena) split(x, k int) (int, int) {
	if x == 0 {
		return 0, 0
	}
	v := &a.wires[x]
	if v.first >= k {
		return 0, x
	}
	if v.last < k {
		return x, 0
	}
	if v.cut != k {
		panic("crossing outside its own branch")
	}
	return v.left, v.right
}

// Each pair has two nonzero operands. class maps the original demand
// to a unique pair. linked lists and marks only touch participating IDs.
type rotationPair struct{ x, y, weight, class, next int }

func (a *rotationArena) group(src, dst []rotationPair) []rotationPair {
	dst = dst[:0]
	for i, p := range src {
		u := &a.wires[p.x]
		src[i].next = u.head
		u.head = i + 1
	}
	for _, r := range src {
		u := &a.wires[r.x]
		for h := u.head; h != 0; {
			p := &src[h-1]
			v := &a.wires[p.y]
			if v.mark == 0 || dst[v.mark-1].x != p.x {
				dst = append(dst, rotationPair{x: p.x, y: p.y})
				v.mark = len(dst)
			}
			p.class = v.mark - 1
			dst[p.class].weight += p.weight
			h = p.next
		}
		u.head = 0
	}
	for _, p := range dst {
		a.wires[p.y].mark = 0
	}
	return dst
}

func (a *rotationArena) drop(x, weight int) {
	p := &a.wires[x]
	p.users -= weight
	if p.users == 0 {
		a.live--
	}
	if p.users < 0 {
		panic("negative label use")
	}
}

// Fresh combinations here have support on both sides of the original
// cut. They cannot equal old labels in a single projected child.
func (a *rotationArena) add(cut int, pairs []rotationPair) int {
	first := len(a.wires)
	for _, p := range pairs {
		a.wires = append(a.wires, rotationWire{
			first: a.wires[p.x].first, last: a.wires[p.y].last,
			cut: cut, left: p.x, right: p.y, users: p.weight,
		})
	}
	a.live += len(pairs)
	return first
}
