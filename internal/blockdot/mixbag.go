//go:build armprobe || chainbench

package blockdot

type MixBagRule uint8

const (
	MixBagBytes   MixBagRule = iota // minimize bytes, allowing partial assignment
	MixBagSteps                     // choose one stream by ARMv6 instructions
	MixBagLiteral                   // prefer SDOT while the literal length fits
	MixBagRuns                      // use runs whenever inline is unavailable
	MixBagSplit                     // minimize ARMv6 instructions, allowing partial assignment
)

// One four-byte header per nonzero class. High half = row count minus
// one. Low half either stores the entire word or selects a stream.
// The upper bounds do not depend on which groups came before it.
const (
	mixBagInlineLimit = 247
	mixBagWordBase    = 0xf700 // length 1..1280
	mixBagBothBase    = 0xfc00 // run count 1..512 followed by a literal length
	mixBagRunBase     = 0xfe00 // length 1..512
)

type MixBag4 Bag4

func (p *MixBag4) Bytes() int    { return (*Bag4)(p).Bytes() }
func (p *MixBag4) WorkLen4() int { return 0 }

// A partial plan emits a prefix per coefficient as 256-term runs and
// concatenates the unassigned suffixes as a single literal word. drop
// identifies the one (nonzero) coefficient shortened for a better tail.
type mixBagChoice struct {
	code     uint16
	literals int
	drop     int8
}

func mixBagCode(word []int8, f int, rule MixBagRule) mixBagChoice {
	n := len(word)
	if n <= mixBagInlineLimit && word[0] == word[n-1] {
		return mixBagChoice{code: uint16(n-1)<<8 | uint16(uint8(word[0]))}
	}
	// At most 255+floor((65536-255)/256) = 510 runs.
	r, t, short, l := 0, n/4, 0, 0
	threshold := 4
	if rule == MixBagBytes {
		threshold = 2
	}
	var first int8
	for i := 0; i < n; {
		j := i + 1
		for j < n && word[j] == word[i] {
			j++
		}
		h := j - i
		r += (h + 255) / 256
		t -= h / 4
		c := h % 256
		if c > 0 && c < threshold {
			short++
			l += c
		} else if first == 0 && c%4 != 0 {
			first = word[i]
		}
		i = j
	}
	// Relative to a literal group, each run group costs two
	// additional dispatch instructions. Split groups need four more.
	stepDiff := f*(16*r-4-5*n+6*t) + 2
	steps := rule == MixBagSteps || rule == MixBagSplit
	useRuns := rule == MixBagRuns || steps && stepDiff <= 0 || rule == MixBagBytes && 2*r < n
	// Above 1280 the run representation always beats literals
	// on both costs. The literal control uses it as its escape.
	var pick mixBagChoice
	if n > mixBagBothBase-mixBagWordBase || useRuns {
		pick.code = uint16(mixBagRunBase + r - 1)
	} else {
		pick.code = uint16(mixBagWordBase + n - 1)
		pick.literals = n
	}
	if short == 0 || short == r || rule != MixBagSplit && rule != MixBagBytes {
		return pick
	}
	both := mixBagChoice{code: uint16(mixBagBothBase + r - short - 1), literals: l}
	// Relative to all runs: remove each short symbol, put its terms
	// in a shared tail, and advance both stream pointers once per row.
	over := 6 - 16*short + 3*l + 2*(l/4+l%4)
	if rule == MixBagSplit && l%4 == 3 && first != 0 {
		both.drop = first
		both.literals++
		over--
	}
	bill := 2*(1+r-short) + both.literals
	if rule == MixBagBytes {
		if bill < min(n, 2*r) {
			return both
		}
	} else {
		split := stepDiff + f*over + 4
		best := min(stepDiff, 0)
		pureBytes := n
		if stepDiff <= 0 {
			pureBytes = 2 * r
		}
		if split < best || split == best && bill < pureBytes {
			return both
		}
	}
	return pick
}

// Visit a sorted word by coefficient, with [i,h) going into runs and
// [h,j) going into literals. The same split is used to permute indices.
func mixBagVisit(word []int8, rule MixBagRule, drop int8, visit func(i, h, j int)) {
	threshold := 4
	if rule == MixBagBytes {
		threshold = 2
	}
	for i := 0; i < len(word); {
		j := i + 1
		for j < len(word) && word[j] == word[i] {
			j++
		}
		h := j
		if c := (j - i) % 256; c < threshold {
			h -= c
		}
		if word[i] == drop {
			h--
		}
		visit(i, h, j)
		i = j
	}
}

func TryMixBag4(src []int8, m, k int, rule MixBagRule) *MixBag4 {
	if !cutShape(src, m, k) || m > 65536 || rule > MixBagSplit {
		return nil
	}
	o := makeBagOrder(src, m, k, BagSorted)
	d := 0
	for i := o.blank; i < m; i = o.end(i, BagSorted) {
		d++
	}
	p := &MixBag4{k: k, blank: o.blank, rows: o.rows, positions: make([]uint16, len(o.data)), header: make([]uint32, d)}
	v, r, at, g := 0, 0, 0, 0
	var tmp []uint16
	for i := o.blank; i < m; {
		j := o.end(i, BagSorted)
		word := o.word(i)
		q := mixBagCode(word, j-i, rule)
		code := q.code
		switch {
		case code >= mixBagRunBase:
			r += int(code) - mixBagRunBase + 1
		case code >= mixBagBothBase:
			r += 2 + int(code) - mixBagBothBase
			if cap(tmp) < len(word) {
				tmp = make([]uint16, len(word))
			}
		}
		v += q.literals
		p.header[g] = uint32(j-i-1)<<16 | uint32(code)
		g++
		for _, row := range o.rows[i:j] {
			begin := k * int(row)
			dest := p.positions[at : at+len(word)]
			if code >= mixBagBothBase && code < mixBagRunBase {
				bagPositions(tmp[:len(word)], src[begin:begin+k], word, true)
				x, y := 0, len(word)-q.literals
				mixBagVisit(word, rule, q.drop, func(a, b, c int) {
					x += copy(dest[x:], tmp[a:b])
					y += copy(dest[y:], tmp[b:c])
				})
			} else {
				bagPositions(dest, src[begin:begin+k], word, true)
			}
			at += len(word)
		}
		i = j
	}
	p.values = make([]int8, v)
	p.runs = make([]uint16, r)
	v, r = 0, 0
	i := p.blank
	for _, h := range p.header {
		word := o.word(i)
		switch code := uint16(h); {
		case code >= mixBagRunBase:
			r += bagRuns(p.runs[r:], word)
		case code >= mixBagBothBase:
			q := mixBagCode(word, 1+int(h>>16), rule)
			p.runs[r] = uint16(q.literals)
			r++
			mixBagVisit(word, rule, q.drop, func(a, b, c int) {
				r += bagRuns(p.runs[r:], word[a:b])
				v += copy(p.values[v:], word[b:c])
			})
		case code >= mixBagWordBase:
			v += copy(p.values[v:], word)
		}
		i += 1 + int(h>>16)
	}
	return p
}

func (p *MixBag4) MulGo4(dst []int32, b []int8, _ []uint32) error {
	if !(*Bag4)(p).valid(dst, b) {
		return ErrShape
	}
	for _, r := range p.rows[:p.blank] {
		lanes{}.put(dst, int(r))
	}
	i, pos, x, y := p.blank, 0, 0, 0
	for _, h := range p.header {
		c, f := int(uint16(h)), 1+int(h>>16)
		d, l := 0, 0
		switch {
		case c >= mixBagRunBase:
			d = 1 + c - mixBagRunBase
		case c >= mixBagBothBase:
			d = 1 + c - mixBagBothBase
			l = int(p.runs[y])
			y++
		case c >= mixBagWordBase:
			l = 1 + c - mixBagWordBase
		}
		for _, r := range p.rows[i : i+f] {
			var total lanes
			add := func(v int8, count int) {
				for _, a := range p.positions[pos : pos+count] {
					k := int(a) * 4
					for q, w := range b[k : k+4] {
						total[q] += int32(w) * int32(v)
					}
				}
				pos += count
			}
			if c < mixBagWordBase {
				add(int8(c), 1+c/256)
			}
			for _, w := range p.runs[y : y+d] {
				add(int8(w), 1+int(w>>8))
			}
			for _, v := range p.values[x : x+l] {
				add(v, 1)
			}
			total.put(dst, int(r))
		}
		i += f
		x += l
		y += d
	}
	return nil
}
