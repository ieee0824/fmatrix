package factorgrid

// For each intermediate value keep its earliest reachable output and
// the next 31 relative membership bits. No output sets are materialized.
// A zero mask denotes an uninitialized value.
type windowReach struct {
	at   int
	mask uint32
}

func (r *windowReach) join(s windowReach) {
	switch {
	case r.mask == 0:
		*r = s
	case s.at < r.at:
		r.mask = s.mask | (r.mask << uint(r.at-s.at))
		r.at = s.at
	default:
		r.mask |= s.mask << uint(s.at-r.at)
	}
}

type windowRead struct {
	windowReach
	prev int
}
type windowValue struct {
	windowReach
	last, head, uses int
	open, close      int
}
type windowBucket struct {
	open, close, base, jobs int
}
type windowEvents struct {
	values  []windowValue
	reads   []windowRead
	buckets []windowBucket
}

// Propagate first-touch sets from the physical outputs to the leaves.
// Here a one-use value can stay in the graph: its interval is empty.
func (a *tapeGraph) windowEvents() windowEvents {
	products := len(a.products)
	e := windowEvents{
		values:  make([]windowValue, products+len(a.gates)),
		reads:   make([]windowRead, 0, 2*len(a.gates)+len(a.roots)),
		buckets: make([]windowBucket, len(a.roots)+1),
	}
	use := func(id int, s windowReach) {
		if id <= a.inputs {
			return
		}
		v := &e.values[id-a.inputs-1]
		e.reads = append(e.reads, windowRead{s, v.head})
		v.head = len(e.reads)
		v.uses++
		v.join(s)
		v.last = max(v.last, s.at)
	}
	for i, x := range a.roots {
		use(x, windowReach{i, 1})
	}
	for j := len(a.gates) - 1; j >= 0; j-- {
		v := e.values[products+j].windowReach
		use(a.gates[j].x, v)
		use(a.gates[j].y, v)
	}
	for i := range e.values {
		v := &e.values[i]
		if v.at == v.last {
			continue
		}
		x, y := &e.buckets[v.at], &e.buckets[v.last]
		v.open, x.open = x.open, i+1
		v.close, y.close = y.close, i+1
		x.jobs++
		y.jobs += v.uses
		e.buckets[v.at+1].base++
		e.buckets[v.last+1].base--
	}
	for i := 1; i < len(e.buckets); i++ {
		e.buckets[i].base += e.buckets[i-1].base
	}
	return e
}

// At boundary k, outputs < k-radius are complete. The set bits indicate
// the other completed outputs in [k-radius,k+radius). An interval opens
// when at least one consumer is touched. It closes when all are touched.
// This remains valid with products, unshared intermediates and zero rows.
func (e *windowEvents) price(k, radius int, masks []uint32, dst, hist []int32) {
	lo, hi := k-radius, k+radius
	start := max(0, lo)
	base := int32(e.buckets[start].base)
	if hist == nil {
		for i := range dst {
			dst[i] = base
		}
	} else {
		clear(hist)
		hist[0] = base
	}
	for t := start; t < min(len(e.buckets)-1, hi); t++ {
		for id := e.buckets[t].open; id > 0; {
			v := &e.values[id-1]
			test := v.mask << uint(t-lo)
			if hist == nil {
				for j, s := range masks {
					if s&test != 0 {
						dst[j]++
					}
				}
			} else {
				hist[0]++
				hist[int(test)&(len(hist)-1)]--
			}
			id = v.open
		}
		for id := e.buckets[t].close; id > 0; {
			v := &e.values[id-1]
			var need [16]uint32
			b := 0
			for j := v.head; j > 0; {
				r := e.reads[j-1]
				j = r.prev
				if r.at < lo {
					continue
				}
				need[b] = r.mask << uint(r.at-lo)
				b++
				// Distinct consumers have disjoint reachable sets. A prefix
				// with only radius positions in this window cannot hit more.
				if b > radius {
					break
				}
			}
			if b <= radius && hist != nil {
				windowClose(hist, need[:b])
			} else if b <= radius {
			candidates:
				for j, s := range masks {
					for _, x := range need[:b] {
						if s&x == 0 {
							continue candidates
						}
					}
					dst[j]--
				}
			}
			id = v.close
		}
	}
	if hist != nil {
		windowZeta(hist, masks, dst)
	}
}
