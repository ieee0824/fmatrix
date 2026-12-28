// Package ternplan combines signed column searches with a fixed ARM1176
// instruction objective. No timing sample or right-hand value enters a plan.
package ternplan

import (
	"errors"

	"fmatrix/internal/booklut"
	"fmatrix/internal/booksearch"
	"fmatrix/internal/indexpanel"
)

// Method order is a part of the tie break.
type Method uint8

const (
	Plain2 Method = iota
	Plain4
	PDual2
	PDual4
	LUT2
	LUT4
	LUT4Dual
	Count
)

func (m Method) String() string {
	if m >= Count {
		return "invalid"
	}
	return [...]string{"plain2", "plain4", "pdual2", "pdual4", "lut2", "lut4", "lut4dual"}[m]
}

// Limit is the maximum byte size of the corresponding method's right table.
func (m Method) Limit() int {
	switch m {
	case Plain2, PDual2, LUT2:
		return 2048
	case Plain4, PDual4, LUT4, LUT4Dual:
		return 4096
	}
	return 0
}

// Candidate owns the short program and metadata. Hints are discarded after
// packing. Bytes includes the program and the entire retained selector stream.
type Candidate struct {
	Method              Method
	Dual                bool
	Slots, Terms, Bytes int
	Program, Hints      []byte
	Build, Scan         int
}

func (c Candidate) Right() int {
	if c.Dual {
		return 16 * c.Slots
	}
	return 8 * c.Slots
}

func (c Candidate) Instructions() int { return c.Build + c.Scan }

func (c Candidate) Pack(a []int8, m int) (*indexpanel.TritBook, error) {
	src := indexpanel.BookBasis
	if c.Method >= LUT2 {
		src = indexpanel.BookLUT
	} else if len(c.Program) == 0 && c.Slots == 128 {
		return indexpanel.PackTritDirect(a, m, c.Dual, c.Bytes)
	} else if indexpanel.TritPreferTile(m, len(c.Program)/4, c.Slots, c.Dual, c.Terms) {
		src = indexpanel.BookTile
	}
	return indexpanel.PackTritBook(a, m, 128, src, c.Dual, c.Slots, c.Bytes, c.Program, c.Hints)
}

func (c *Candidate) price(m, zero int) {
	d := len(c.Program) / 4
	c.Build = 315
	c.Scan = 4 + 4*c.Terms + 15*m
	if c.Dual {
		c.Build = 616
		c.Scan -= 4*m + zero
	}
	if d > 0 {
		c.Build += 10 + 11*d + 2*((d+7)/8)
		if c.Dual {
			c.Build++
		}
	}
}

func (c Candidate) less(y Candidate) bool {
	if c.Instructions() != y.Instructions() {
		return c.Instructions() < y.Instructions()
	}
	if c.Bytes != y.Bytes {
		return c.Bytes < y.Bytes
	}
	if c.Right() != y.Right() {
		return c.Right() < y.Right()
	}
	return c.Method < y.Method
}

// List holds up to seven methods. Unpopulated entries
// have zero slots and never enter the comparison.
type List [Count]Candidate

func (l *List) Best(limit int, actual bool) (Candidate, error) {
	var pick Candidate
	for i := range l {
		c := &l[i]
		if c.Slots == 0 || c.Right() > limit || !actual && c.Method.Limit() > limit {
			continue
		}
		if pick.Slots == 0 || c.less(pick) {
			pick = *c
		}
	}
	if pick.Slots == 0 {
		return Candidate{}, ErrChoice
	}
	return pick, nil
}

// Mode isolates distance sharing and pair screening. The first three must
// generate identical candidates. Pairs omits interval planning entirely.
// Small and SmallPairs stop at the named two-KiB limit. They cannot be
// used for comparisons by actual allocation against four-KiB methods.
type Mode uint8

const (
	Shared Mode = iota
	Separate
	Unscreened
	Pairs
	Small
	SmallPairs
)

var ErrChoice = errors.New("ternplan: no admissible choice")

// Workspace amortizes search memory across panels. Do not share it between
// concurrent calls. Plans returned from Search survive subsequent calls.
type Workspace struct {
	pairs booksearch.Workspace
	lut   *booklut.Workspace
}

// Search scores up to seven candidates. The right table limit is applied
// afterwards because the actual allocation can be smaller than the named
// hardware budget, in particular for a narrow or sparse tail panel.
func (w *Workspace) Search(a []int8, m int, mode Mode) (List, error) {
	var out List
	var p booksearch.Plans
	var err error
	var dist [8128]uint16
	switch mode {
	case Shared:
		p, err = w.pairs.SearchDistances(a, m, &dist)
	case Separate, Pairs:
		p, err = w.pairs.Search(a, m)
	case Small:
		p, err = w.pairs.Search2(a, m, &dist)
	case SmallPairs:
		p, err = w.pairs.Search2(a, m, nil)
	case Unscreened:
		p, err = w.pairs.SearchAll(a, m, &dist)
	default:
		return out, ErrChoice
	}
	if err != nil {
		return out, err
	}
	for i, x := range [...]booksearch.Plan{p.Plain2, p.Plain4, p.PDual2, p.PDual4} {
		if x.Slots == 0 {
			continue
		}
		out[i] = Candidate{Method: Method(i), Dual: x.Dual, Slots: x.Slots, Terms: x.Terms, Bytes: x.Size, Program: x.Program}
		out[i].price(m, p.Zero)
	}
	if mode == Pairs || mode == SmallPairs {
		return out, nil
	}
	if w.lut == nil {
		w.lut = new(booklut.Workspace)
	}
	var y [2]booklut.Plan
	if mode == Separate {
		y, _, err = w.lut.Search(a, m, 512)
	} else {
		limit := 512
		if mode == Small {
			limit = 256
		}
		y, _, err = w.lut.SearchOrdered(a, m, limit, booklut.Order(&dist))
	}
	if err != nil {
		return List{}, err
	}
	var dual booklut.Plan
	if mode != Small {
		dual, err = y[0].AsDual()
		if err != nil {
			return List{}, err
		}
	}
	for i, x := range [...]booklut.Plan{y[0], y[1], dual} {
		if x.Slots == 0 {
			continue
		}
		method := LUT2 + Method(i)
		out[method] = Candidate{Method: method, Dual: x.Dual, Slots: x.Slots, Terms: x.Terms, Bytes: x.Size, Program: x.Program, Hints: x.Hints}
		out[method].price(m, p.Zero)
	}
	return out, nil
}
