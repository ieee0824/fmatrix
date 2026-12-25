//go:build armprobe || chainbench

package blockdot

type MixBagRule uint8

const (
	MixBagBytes   MixBagRule = iota // minimize the two variable-size payloads
	MixBagSteps                     // minimize the variable ARMv6 row body
	MixBagLiteral                   // prefer SDOT while the literal length fits
	MixBagRuns                      // use runs whenever inline is unavailable
)

// One four-byte header per nonzero class. High half = row count minus
// one. Low half either stores the entire word or selects a stream.
// The upper bounds do not depend on which groups came before it.
const (
	mixBagInlineLimit = 248
	mixBagWordBase    = 0xf800 // length 1..1536
	mixBagRunBase     = 0xfe00 // length 1..512
)

type MixBag4 Bag4

func (p *MixBag4) Bytes() int    { return (*Bag4)(p).Bytes() }
func (p *MixBag4) WorkLen4() int { return 0 }

func mixBagCode(word []int8, rule MixBagRule) uint16 {
	n := len(word)
	if n <= mixBagInlineLimit && word[0] == word[n-1] {
		return uint16(n-1)<<8 | uint16(uint8(word[0]))
	}
	// The alphabet has at most 255 symbols. A k<=65536 row needs
	// at most 255+floor((65536-255)/256) = 510 runs.
	r, t := 0, n/4
	for i := 0; i < n; {
		j := i + 1
		for j < n && word[j] == word[i] {
			j++
		}
		r += (j - i + 255) / 256
		t -= (j - i) / 4
		i = j
	}
	delta := 16*r - 4 - 5*n + 6*t
	useRuns := rule == MixBagRuns || rule == MixBagSteps && delta <= 0 || rule == MixBagBytes && 2*r < n
	// Above 1536 the run representation always wins on both costs.
	// The literal control uses that representation as its escape.
	if n > mixBagRunBase-mixBagWordBase || useRuns {
		return uint16(mixBagRunBase + r - 1)
	}
	return uint16(mixBagWordBase + n - 1)
}

func TryMixBag4(src []int8, m, k int, rule MixBagRule) *MixBag4 {
	if !cutShape(src, m, k) || m > 65536 || rule > MixBagRuns {
		return nil
	}
	o := makeBagOrder(src, m, k, BagSorted)
	d := 0
	for i := o.blank; i < m; i = o.end(i, BagSorted) {
		d++
	}
	p := &MixBag4{k: k, blank: o.blank, rows: o.rows, positions: make([]uint16, len(o.data)), header: make([]uint32, d)}
	v, r, at, g := 0, 0, 0, 0
	for i := o.blank; i < m; {
		j := o.end(i, BagSorted)
		word := o.word(i)
		code := mixBagCode(word, rule)
		switch {
		case code >= mixBagRunBase:
			r += int(code) - mixBagRunBase + 1
		case code >= mixBagWordBase:
			v += len(word)
		}
		p.header[g] = uint32(j-i-1)<<16 | uint32(code)
		g++
		for _, row := range o.rows[i:j] {
			begin := k * int(row)
			bagPositions(p.positions[at:at+len(word)], src[begin:begin+k], word, true)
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
		code, f := int(uint16(h)), 1+int(h>>16)
		n := 1
		switch {
		case code >= mixBagRunBase:
			n = 1 + code - mixBagRunBase
		case code >= mixBagWordBase:
			n = 1 + code - mixBagWordBase
		}
		for _, r := range p.rows[i : i+f] {
			var total lanes
			for j := 0; j < n; j++ {
				v, count := int8(code), 1+code/256
				switch {
				case code >= mixBagRunBase:
					run := p.runs[y+j]
					v, count = int8(run), 1+int(run>>8)
				case code >= mixBagWordBase:
					v, count = p.values[x+j], 1
				}
				for _, a := range p.positions[pos : pos+count] {
					k := int(a) * 4
					for l, w := range b[k : k+4] {
						total[l] += int32(w) * int32(v)
					}
				}
				pos += count
			}
			total.put(dst, int(r))
		}
		i += f
		switch {
		case code >= mixBagRunBase:
			y += n
		case code >= mixBagWordBase:
			x += n
		}
	}
	return nil
}
