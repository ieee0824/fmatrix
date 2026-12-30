package main

import "math/bits"

// A field stream stores fixed-width unsigned values in little-endian
// bit order. An ID for a bank of one position consumes no bits.
type field struct {
	width, n int
	data     []byte
}

func (f *field) append(x int) {
	if x < 0 || x >= 1<<f.width {
		panic("transfers: field overflow")
	}
	pos := f.n * f.width
	f.n++
	for j := 0; j < f.width; j++ {
		if pos%8 == 0 {
			f.data = append(f.data, 0)
		}
		f.data[pos/8] |= byte(x>>j&1) << (pos % 8)
		pos++
	}
}

func (f field) at(i int) int {
	if i < 0 || i >= f.n {
		panic("transfers: field overrun")
	}
	x := 0
	for j := 0; j < f.width; j++ {
		pos := i*f.width + j
		x |= int(f.data[pos/8]>>(pos%8)&1) << j
	}
	return x
}

type bank int

const (
	none bank = iota
	fastBank
	slowBank
)

type slot struct {
	bank bank
	id   int
}

// Every record mentions at most one ID in either bank. A delayed
// spill reuses the incoming slow slot and releases the fast slot
// for the outgoing value, if any.
type record struct {
	before, after bank
	fast, slow    int
	move          bool
}

func (r record) needsFast() bool { return r.before == fastBank || r.after == fastBank || r.move }
func (r record) needsSlow() bool { return r.before == slowBank || r.after == slowBank }

type tape struct {
	fastSlots, slowSlots int
	control, fast, slow  field
}

func (p *tape) bytes() int {
	return len(p.control.data) + len(p.fast.data) + len(p.slow.data)
}

func (p *tape) emit(in, out slot, moved int) {
	code := int(3*in.bank + out.bank - 1)
	if code < 0 {
		panic("transfers: unused value")
	}
	if moved >= 0 {
		if in.bank != slowBank || out.bank == slowBank {
			panic("transfers: no slow position for delayed spill")
		}
		code |= 8
	}
	p.control.append(code)
	fi, si := moved, -1
	for _, s := range [...]slot{in, out} {
		switch s.bank {
		case fastBank:
			if fi >= 0 && fi != s.id {
				panic("transfers: conflicting fast IDs")
			}
			fi = s.id
		case slowBank:
			if si >= 0 && si != s.id {
				panic("transfers: conflicting slow IDs")
			}
			si = s.id
		}
	}
	if fi >= 0 {
		p.fast.append(fi)
	}
	if si >= 0 {
		p.slow.append(si)
	}
}

// walk reads all three streams in the requested direction. No event
// list, virtual names or spill queue are consulted during decoding.
func (p *tape) walk(back bool, visit func(int, record)) {
	fi, si, step := 0, 0, 1
	if back {
		fi, si, step = p.fast.n-1, p.slow.n-1, -1
	}
	for j := range p.control.n {
		i := j
		if back {
			i = p.control.n - 1 - j
		}
		code := p.control.at(i)
		pair := bank((code & 7) + 1)
		r := record{before: pair / 3, after: pair % 3, fast: -1, slow: -1, move: code&8 != 0}
		if r.needsFast() {
			r.fast = p.fast.at(fi)
			fi += step
		}
		if r.needsSlow() {
			r.slow = p.slow.at(si)
			si += step
		}
		visit(i, r)
	}
	if back && (fi != -1 || si != -1) || !back && (fi != p.fast.n || si != p.slow.n) {
		panic("transfers: unread address fields")
	}
}

func freeList(n int) []int {
	a := make([]int, n)
	for i := range a {
		a[i] = n - i - 1
	}
	return a
}

func pop(a *[]int) int {
	n := len(*a) - 1
	if n < 0 {
		panic("transfers: no free slot")
	}
	x := (*a)[n]
	*a = (*a)[:n]
	return x
}

// Reserve exactly peak-fast slow slots. The oldest unprotected runs
// occupy them. Younger runs can stay fast until a slow slot is released.
// Every unprotected gap meets a cut saturated by protected gaps, so
// delayed spills must finish before the first use in their run.
func (t *trace) pack(hot []bool, fast int) *tape {
	slow := max(0, t.peak-fast)
	p := &tape{fastSlots: fast, slowSlots: slow}
	p.control.width = 4
	p.fast.width = bits.Len(uint(max(0, fast-1)))
	p.slow.width = bits.Len(uint(max(0, slow-1)))
	f, s := freeList(fast), freeList(slow)
	where := make([]slot, len(t.events))
	var queue []int
	head := 0
	for i, x := range t.owner {
		prev, next := t.prev[i], t.next[i]
		in := where[x]
		if prev >= 0 && (in.bank == none || (in.bank == fastBank) != hot[prev]) {
			panic("transfers: wrong bank or delayed spill missed its deadline")
		}
		var out slot
		moved := -1
		if prev >= 0 && next >= 0 && hot[prev] == hot[i] {
			out = in
		} else {
			switch in.bank {
			case fastBank:
				f = append(f, in.id)
			case slowBank:
				if head < len(queue) {
					y := queue[head]
					head++
					moved = where[y].id
					if where[y].bank != fastBank {
						panic("transfers: invalid spill queue")
					}
					where[y] = in
					f = append(f, moved)
				} else {
					s = append(s, in.id)
				}
			}
			if next >= 0 {
				if !hot[i] && len(s) > 0 {
					out = slot{slowBank, pop(&s)}
				} else {
					out = slot{fastBank, pop(&f)}
					if !hot[i] {
						queue = append(queue, x)
					}
				}
			}
		}
		where[x] = out
		p.emit(in, out, moved)
	}
	if head != len(queue) || len(f) != fast || len(s) != slow {
		panic("transfers: unreleased slot")
	}
	return p
}
