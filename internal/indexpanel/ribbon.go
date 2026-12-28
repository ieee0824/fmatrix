//go:build !armprobe || (ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import "fmatrix/internal/arbor"

// Ribbon keeps the input order and shares length headers only between
// consecutive rows. Its plans are private. No encoded stream is accepted
// from callers. Values taken from the raw matrix never act as headers.
type RibbonMode byte

const (
	RibbonPlain RibbonMode = iota
	RibbonSingle
	RibbonLines
	RibbonRepeat
	RibbonTogether
	RibbonCross
	RibbonExpand
	RibbonGreedy
)

type Ribbon struct {
	Quads
	signed bool
}

const (
	ribNormal byte = iota
	ribLine
	ribCopy
	ribAcross
)

type ribStep struct {
	cost    int
	n, w, k byte
}

func (s ribStep) header() byte {
	n, w := int(s.n), int(s.w)
	switch s.k {
	case ribLine:
		return byte(-2 - 4*(w-1) - (n - 1))
	case ribCopy:
		return byte(-34 - w)
	case ribAcross:
		return byte(-43 - 2*(w-1) - (n/2 - 1))
	default:
		return s.w
	}
}

func ribDecode(h byte) (k byte, n, w int) {
	v := -int(int8(h))
	switch {
	case v <= 0:
		return ribNormal, 1, -v
	case v < 34:
		return ribLine, 1 + (v-2)%4, 1 + (v-2)/4
	case v < 43:
		return ribCopy, 0, v - 34
	default:
		return ribAcross, 2 + 2*((v-43)%2), 1 + (v-43)/2
	}
}

func ribUnits(w int) int   { return 17*(w/4) + 5*(w%4) }
func normalCost(w int) int { return 13 + 19*(w/4) + 5*(w%4) }
func ribGroup(n, w int, fold bool) (int, byte) {
	if fold && w&3 != 0 && (n*w)&3 == 0 {
		return 8 + 6*n + 17*(n*w/4), ribAcross
	}
	return 8 + n*(6+ribUnits(w)), ribLine
}

type ribRows struct {
	at  []int
	ids []byte
}

func (rows ribRows) row(i int) []byte { return rows.ids[rows.at[i]:rows.at[i+1]] }
func (rows ribRows) width(i int) int  { return rows.at[i+1] - rows.at[i] }
func (rows ribRows) same(i, j int) bool {
	a, b := rows.row(i), rows.row(j)
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// A length of 128 is valid in the old unsigned format. Keep that format
// for the whole matrix if it would conflict with a signed header.
func ribRead(p *Quads, onlyCheck bool) (ribRows, bool) {
	var rows ribRows
	if !onlyCheck {
		rows.at = make([]int, p.m+1)
		rows.ids = make([]byte, len(p.data)-p.start-p.m)
	}
	lo, hi := p.start, len(p.data)
	for i := range p.m {
		hi--
		t := int(p.data[hi])
		if t >= 128 {
			return ribRows{}, false
		}
		if onlyCheck {
			hi -= t & 3
			continue
		}
		k := t &^ 3
		dst := rows.ids[rows.at[i] : rows.at[i]+t]
		copy(dst, p.data[lo:lo+k])
		lo += k
		for j := k; j < t; j++ {
			hi--
			dst[j] = p.data[hi]
		}
		rows.at[i+1] = rows.at[i] + t
	}
	return rows, true
}

func (rows ribRows) greedy(plan []ribStep) {
	m := len(rows.at) - 1
	for i := 0; i < m; {
		t := rows.width(i)
		s := ribStep{n: 1, w: byte(t)}
		if t <= 8 {
			n := 1
			for n < 255 && i+n < m && rows.same(i, i+n) {
				n++
			}
			if n > 1 {
				s.n, s.k = byte(n), ribCopy
			} else if t > 0 {
				for n < 4 && i+n < m && rows.width(i+n) == t {
					n++
				}
				c, k := ribGroup(n, t, true)
				if c < n*normalCost(t) {
					s.n, s.k = byte(n), k
				}
			}
		}
		plan[i] = s
		i += int(s.n)
	}
}

// All attainable widths of a row form an interval. Every expansion
// adds one term and never affects another row. Only widths up to eight
// need to be distinguished.
func (rows ribRows) dp(plan []ribStep, mode RibbonMode, r *arbor.Recipe) {
	var leaves [255]byte
	if mode == RibbonExpand {
		for j := range 128 {
			leaves[j] = 1
		}
		for j := range r.Count() {
			x, y := r.Pair(j)
			leaves[128+j] = min(8, leaves[x]+leaves[y])
		}
	}
	var upper [4]int
	lines := mode != RibbonRepeat
	repeat := mode >= RibbonRepeat
	cross := mode >= RibbonCross
	run := 1
	m := len(rows.at) - 1
	for i := range m {
		end := i + 1
		t := rows.width(i)
		best := ribStep{cost: plan[i].cost + normalCost(t), n: 1, w: byte(t)}
		if lines && t > 0 && t <= 8 {
			u := t
			if mode == RibbonExpand {
				u = 0
				for _, v := range rows.row(i) {
					u += int(leaves[v])
				}
			}
			upper[i&3] = min(8, u)
			width, maxW := 0, 8
			for n := 1; n <= min(4, end); n++ {
				j := end - n
				v := rows.width(j)
				if v == 0 || v > 8 {
					break
				}
				width = max(width, v)
				maxW = min(maxW, upper[j&3])
				if width > maxW {
					break
				}
				c, k := ribGroup(n, width, cross)
				c += plan[j].cost
				if c < best.cost {
					best = ribStep{cost: c, n: byte(n), w: byte(width), k: k}
				}
				if mode == RibbonSingle {
					break
				}
			}
		}
		// Deleting the last row of a legal group saves at least
		// three instructions, even if a 2-copy group becomes a
		// normal row. Hence F(j)-3*j never decreases. One longest
		// repeat suffices and wins any tie among repeats.
		if repeat && t <= 8 && i > 0 && rows.same(i-1, i) {
			run = min(255, run+1)
			c := plan[end-run].cost + 14 + ribUnits(t) + 3*run
			if c < best.cost {
				best = ribStep{cost: c, n: byte(run), w: byte(t), k: ribCopy}
			}
		} else {
			run = 1
		}
		plan[end] = best
	}
	// Change predecessor entries to forward steps in place.
	for next := plan[m]; m > 0; {
		m -= int(next.n)
		next, plan[m] = plan[m], next
	}
}

func ribOpen(tmp *[8]byte, row []byte, w int, r *arbor.Recipe) []byte {
	if len(row) == w {
		return row
	}
	n := copy(tmp[:], row)
	for n < w {
		n--
		x, y := r.Pair(int(tmp[n]) - 128)
		for _, v := range [2]byte{byte(x), byte(y)} {
			i := n
			for i > 0 && tmp[i-1] > v {
				tmp[i] = tmp[i-1]
				i--
			}
			tmp[i] = v
			n++
		}
	}
	return tmp[:w]
}

func (rows ribRows) encode(p *Quads, plan []ribStep, r *arbor.Recipe) []byte {
	size := p.start
	for i := 0; i < p.m; {
		s := plan[i]
		if s.k == ribCopy {
			size += 2 + int(s.w)
		} else {
			size += 1 + int(s.n)*int(s.w)
		}
		i += int(s.n)
	}
	data := make([]byte, size)
	copy(data, p.data[:p.start])
	lo, hi := p.start, size
	var tmp [8]byte
	for i := 0; i < p.m; {
		s := plan[i]
		hi--
		data[hi] = s.header()
		n, w := int(s.n), int(s.w)
		if s.k == ribCopy {
			hi--
			data[hi] = s.n
			n = 1
		}
		k := w &^ 3
		if s.k == ribAcross {
			k = w
		}
		for j := range n {
			v := ribOpen(&tmp, rows.row(i+j), w, r)
			lo += copy(data[lo:], v[:k])
			for _, x := range v[k:] {
				hi--
				data[hi] = x
			}
		}
		i += int(s.n)
	}
	if lo != hi {
		panic("ribbon size mismatch")
	}
	return data
}

func PackRibbon(a []int8, m, k int, mode RibbonMode, r *arbor.Recipe, hint int) (*Ribbon, error) {
	if mode > RibbonGreedy || m > (int(^uint(0)>>1)-512)/700 {
		return nil, ErrShape
	}
	p, e := PackSprout(a, m, k, SproutSized, r, hint)
	if e != nil {
		return nil, e
	}
	rows, ok := ribRead(p, mode == RibbonPlain)
	if !ok || mode == RibbonPlain {
		return &Ribbon{*p, ok}, nil
	}
	plan := make([]ribStep, m+1)
	if mode == RibbonGreedy {
		rows.greedy(plan)
	} else {
		rows.dp(plan, mode, r)
	}
	p.data = rows.encode(p, plan, r)
	return &Ribbon{*p, true}, nil
}

// BackingBytes includes unused capacity retained by streaming encoders.
// Bytes counts the stream (including any deliberately stored gap).
func (p *Ribbon) BackingBytes() int { return cap(p.data) }

// Header -57 is an unused width-eight crossing. The linked ARM table
// returns immediately at this slot. Only PackThreadGap emits this byte.
const ribStop byte = 256 - 57

func (p *Ribbon) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.signed {
		return p.Quads.Mul4(dst, b, w)
	}
	if p.ribbonNative(dst, b, w) {
		return nil
	}
	p.ribbonGo(dst, b, w)
	return nil
}

func (p *Ribbon) ribbonGo(dst []int32, b []int8, w []uint32) {
	n := 2 * int(p.data[0])
	pairs := p.data[1 : 1+n]
	flip := p.data[1+n:]
	var origin uint64
	for j := range 128 {
		v := codeInput(b, j, false)
		if flip[j/8]>>(j&7)&1 != 0 {
			origin = roundAdd(origin, v, false)
			v = altMinus(v)
		}
		putRoundEntry(w, j, v)
	}
	for j := 0; j < n; j += 2 {
		x, y := roundEntry(w, int(pairs[j])), roundEntry(w, int(pairs[j+1]))
		putRoundEntry(w, 128+j/2, roundAdd(x, y, false))
	}
	putRoundEntry(w, 128+n/2, origin)
	lo, hi, out := p.start, len(p.data), 0
	for lo < hi {
		hi--
		if p.data[hi] == ribStop {
			if out != 4*p.m {
				panic("early ribbon stop")
			}
			return
		}
		kind, count, width := ribDecode(p.data[hi])
		reps, k := 1, width&^3
		if kind == ribAcross {
			k = width
		}
		if kind == ribCopy {
			hi--
			reps, count = int(p.data[hi]), 1
		}
		for range count {
			acc := origin
			for _, x := range p.data[lo : lo+k] {
				acc = roundAdd(acc, roundEntry(w, int(x)), false)
			}
			lo += k
			for step := k; step < width; step++ {
				hi--
				acc = roundAdd(acc, roundEntry(w, int(p.data[hi])), false)
			}
			for range reps {
				projectStore(dst[out:], acc)
				out += 4
			}
		}
	}
	if lo != hi || out != 4*p.m {
		panic("ribbon framing")
	}
}
