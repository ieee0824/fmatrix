package ternary

import (
	"slices"

	"fmatrix/internal/indexpanel"
	"fmatrix/internal/ternplan"
	"fmatrix/internal/tritparent"
)

// These are A32 kernel instructions, not predicted nanoseconds. The
// constants are independently checked against the Gray, Narrow and
// Bipolar encoders. All include rebuilding the right table each time.
type candidate struct {
	method             string
	size, table, price int
	parent             []byte
	dict               *ternplan.Candidate
}
type candidates []candidate

func (c candidates) bestIndex() int {
	idx := 0
	for i, v := range c {
		b := c[idx]
		if v.price < b.price || v.price == b.price && (v.size < b.size || v.size == b.size && v.table < b.table) {
			idx = i
		}
	}
	return idx
}
func (c candidates) best() candidate { return c[c.bestIndex()] }

// Only discard a menu entry if another one fits every left budget that
// accepts it, with no larger cost. Right limits have already been applied.
func (c candidates) keep(v candidate) candidates {
	for _, u := range c {
		if u.price <= v.price && u.size <= v.size && (u.price < v.price || u.size < v.size || u.table <= v.table) {
			return c
		}
	}
	out := c[:0]
	for _, u := range c {
		if u.price < v.price || u.size < v.size {
			out = append(out, u)
		}
	}
	clear(c[len(out):])
	return append(out, v)
}

func fifth(m int, small bool) int {
	r, h := m%8, 0
	if m >= 8 {
		h++
	}
	if r != 0 {
		h++
	}
	if small {
		return 16383 + 148*m + 87*r + 176*h
	}
	return 16101 + 133*m + 37*r + 120*h
}

type simple struct {
	nz             int
	bytes2, price2 int
	bytes4, price4 int
}

func describe(a []int8, m int) simple {
	s := simple{price2: 1348 + 19, price4: 1342 + 7}
	for i := range m {
		var counts [4]int
		row := a[128*i : 128*i+128]
		for j := range 32 {
			var pos, neg int
			for _, x := range row[4*j : 4*j+4] {
				if x > 0 {
					pos = 1
					s.nz++
				}
				if x < 0 {
					neg = 1
					s.nz++
				}
			}
			bank := 2 * (j / 16)
			counts[bank] += pos
			counts[bank+1] += neg
		}
		for pass := range 2 {
			t := counts[2*pass] + counts[2*pass+1]
			if t <= 14 {
				s.bytes2 += (2 + t + 3) &^ 3
				s.price2 += 19 + 3*pass + 5*t
			} else {
				s.bytes2 += 16
				s.price2 += 151 + 9*pass
			}
		}
		t := counts[0] + counts[1] + counts[2] + counts[3]
		if t <= 29 && slices.Max(counts[:]) <= 15 {
			s.bytes4 += (3 + t + 3) &^ 3
			s.price4 += 32 + 5*t
		} else {
			s.bytes4 += 32
			s.price4 += 301
		}
	}
	return s
}

type searcher struct {
	books   *ternplan.Workspace
	parents *tritparent.Workspace
}

func (s *searcher) candidates(a []int8, m int, o Options) (candidates, error) {
	limit := 32 * m
	pooled := o.Strategy == Pooled
	list := make(candidates, 0, 6)
	offer := func(v candidate) {
		if v.table <= o.TableBytes && (pooled || v.size <= limit) {
			list = list.keep(v)
		}
	}
	if err := s.enumerate(a, m, o, offer); err != nil {
		return nil, err
	}
	if pooled {
		for i := range list {
			// Search owns the parent distances until the next panel.
			list[i].parent = slices.Clone(list[i].parent)
		}
	}
	return list, nil
}

// enumerate exposes every applicable price, including the ones dropped
// as dominated by the planner, for independent audits.
func (s *searcher) enumerate(a []int8, m int, o Options, offer func(candidate)) error {
	stats := describe(a, m)
	limit := 32 * m
	fixed := func(name string, size, table, cost int) {
		offer(candidate{method: name, size: size, table: table, price: cost})
	}
	fixed("raw", 2*m+stats.nz, 0, 4+17*m+4*stats.nz)
	fixed("mask2", limit, 2048, 1373+306*m)
	fixed("mask4", limit, 4096, 1349+298*m)
	fixed("skip2", stats.bytes2, 2048, stats.price2)
	fixed("skip4", stats.bytes4, 4096, stats.price4)
	fixed("walk2", limit, 1944, 7287+204*m)
	fixed("walk4", limit, 3888, 7123+169*m)
	fixed("tri2", 30*m, 1944, 3249+246*m)
	fixed("tri4", 30*m, 3096, 3221+234*m)
	fixed("delta2", limit, 2016, 3250+217*m)
	fixed("delta4", limit, 3456, 3210+198*m)
	fixed("five2", 26*m, 1944, fifth(m, true))
	fixed("five4", 26*m, 3888, fifth(m, false))
	if stats.nz == 128*m {
		fixed("signs42", 16*m, 2048, 2543+173*m)
		fixed("signs44", 16*m, 4096, 2521+169*m)
		fixed("signs672", 20*m, 2048, 6148+116*m)
		fixed("signs674", 20*m, 4096, 6052+102*m)
	}
	if o.Strategy == Fixed {
		return nil
	}
	if s.parents == nil {
		s.parents = new(tritparent.Workspace)
	}
	parents, err := s.parents.Search(a, m)
	if err != nil {
		return err
	}
	addParent := func(method string, p tritparent.Plan) {
		offer(candidate{method: method, size: p.Left, table: p.Table, price: p.Total, parent: p.Hints})
	}
	addParent("ref2", parents.Ref2)
	addParent("ref4", parents.Ref4)
	addParent("escape", parents.Escape)
	addParent("escaperef", parents.EscapeRef)
	if s.books == nil {
		s.books = new(ternplan.Workspace)
	}
	mode := ternplan.Shared
	if o.TableBytes == 2048 {
		mode = ternplan.Small
	}
	books, err := s.books.Search(a, m, mode)
	if err != nil {
		return err
	}
	for _, b := range books {
		if b.Slots == 0 || b.Right() > o.TableBytes {
			continue
		}
		offer(candidate{method: b.Method.String(), size: b.Bytes, table: b.Right(), price: b.Instructions(), dict: &b})
		// A one-byte stream costs more than the same halfword program.
		// It can still be essential to free space for an unrelated tile.
		if b.Method > ternplan.PDual4 || o.Strategy != Pooled && b.Bytes <= limit {
			continue
		}
		x, err := b.BytePrice(a, m)
		if err != nil {
			return err
		}
		name := [...]string{"byte2", "byte4", "bytedual2", "bytedual4"}[b.Method]
		offer(candidate{method: name, size: x.Bytes, table: b.Right(), price: x.Instructions, dict: &b})
	}
	return nil
}

func (c candidate) pack(a []int8, m int) (block, error) {
	p, err := c.materialize(a, m)
	if err != nil {
		return block{}, err
	}
	if p.Bytes() != c.size || p.WorkLen4()*4 != c.table {
		return block{}, errLayout
	}
	return block{plan: p, method: c.method, price: c.price}, nil
}

func (c candidate) materialize(a []int8, m int) (reader, error) {
	switch c.method {
	case "raw":
		return indexpanel.PackTrit(a, m, width, indexpanel.TritRaw, c.size, nil)
	case "ref2":
		return indexpanel.PackTrit(a, m, width, indexpanel.TritRef2, c.size, c.parent)
	case "ref4":
		return indexpanel.PackTrit(a, m, width, indexpanel.TritRef4, c.size, c.parent)
	case "escape", "escaperef":
		return indexpanel.PackTritEscape(a, m, width, c.parent)
	case "mask2":
		return indexpanel.PackTritMasks2(a, m, width)
	case "mask4":
		return indexpanel.PackTritMasks(a, m, width)
	case "skip2":
		return indexpanel.PackTritSkip2(a, m, width)
	case "skip4":
		return indexpanel.PackTritSkip(a, m, width)
	case "walk2":
		return indexpanel.PackTritWalk(a, m, width, 3)
	case "walk4":
		return indexpanel.PackTritWalk(a, m, width, 6)
	case "tri2", "tri4", "delta2", "delta4":
		return indexpanel.PackTritDigits(a, m, width, c.method[len(c.method)-1] == '2', c.method[0] == 'd')
	case "five2", "five4":
		return indexpanel.PackTritFive(a, m, width, c.method == "five2")
	case "signs42", "signs44", "signs672", "signs674":
		mode := 0
		if c.method == "signs672" || c.method == "signs674" {
			mode += 2
		}
		if c.method[len(c.method)-1] == '4' {
			mode++
		}
		return indexpanel.PackTritSigns(a, m, width, mode)
	case "byte2", "byte4", "bytedual2", "bytedual4":
		b := c.dict
		return indexpanel.PackTritByteBook(a, m, width, b.Dual, b.Slots, b.Bytes, b.Program)
	default:
		if c.dict != nil {
			return c.dict.Pack(a, m)
		}
		return nil, errLayout
	}
}
