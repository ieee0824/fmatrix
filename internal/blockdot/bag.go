//go:build armprobe || chainbench

package blockdot

import "math/bits"

// A different factorization of sparse rows: keep the coefficient word
// once, then a list of column permutations for every row using the word.
// Positions are never required to agree between users.
type BagRule uint8

const (
	BagInput    BagRule = iota // one word per row, in source order
	BagDegree                  // one word per row, grouped by number of terms
	BagSequence                // reuse equal coefficient sequences in column order
	BagSorted                  // sort within each row to share a complete multiset
	BagRuns                    // same classes, store (signed coefficient, count-1)
)

type Bag4 struct {
	k, blank        int
	rows, positions []uint16
	header          []uint32 // high: number of rows minus one, low: word length minus one
	values          []int8
	runs            []uint16
}

func (p *Bag4) Bytes() int {
	return 2*(len(p.rows)+len(p.positions)+len(p.runs)) + 4*len(p.header) + len(p.values)
}
func (p *Bag4) WorkLen4() int { return 0 }

type bagOrder struct {
	offset []int
	data   []int8
	rows   []uint16
	blank  int
}

func (o *bagOrder) word(i int) []int8 {
	r := int(o.rows[i])
	return o.data[o.offset[r]:o.offset[r+1]]
}

// A stable radix pass only needs to put equal digits together. Visiting
// bins in encounter order avoids 256 scans for each short sparse key.
func (o *bagOrder) orderWords(begin, end, n int, aux []uint16) {
	if end-begin < 2 {
		return
	}
	var count [256]int
	var used [256]uint8
	for j := n - 1; j >= 0; j-- {
		q := 0
		for _, r := range o.rows[begin:end] {
			d := uint8(o.data[o.offset[r]+j])
			if count[d] == 0 {
				used[q] = d
				q++
			}
			count[d]++
		}
		if q > 1 {
			next := 0
			for _, d := range used[:q] {
				count[d], next = next, next+count[d]
			}
			for _, r := range o.rows[begin:end] {
				d := uint8(o.data[o.offset[r]+j])
				aux[count[d]] = r
				count[d]++
			}
			copy(o.rows[begin:end], aux[:end-begin])
		}
		for _, d := range used[:q] {
			count[d] = 0
		}
	}
}

// Order signed coefficients by their byte codes. Each distinct code
// occupies one run. Repeated coefficients retain increasing columns.
func bagWord(out []int8, row []int8, sorted bool) {
	if !sorted {
		i := 0
		for _, v := range row {
			if v != 0 {
				out[i] = v
				i++
			}
		}
		return
	}
	var seen [4]uint64
	var count [256]int
	for _, v := range row {
		if v != 0 {
			c := uint8(v)
			seen[c>>6] |= 1 << (c & 63)
			count[c]++
		}
	}
	i := 0
	for g, x := range seen {
		for x != 0 {
			c := 64*g + bits.TrailingZeros64(x)
			for j := 0; j < count[c]; j++ {
				out[i] = int8(c)
				i++
			}
			x &= x - 1
		}
	}
}

func makeBagOrder(src []int8, m, k int, rule BagRule) *bagOrder {
	o := &bagOrder{offset: make([]int, m+1), rows: make([]uint16, m)}
	buckets := make([]int, k+1)
	for i := range m {
		n := 0
		for _, v := range src[i*k : (i+1)*k] {
			if v != 0 {
				n++
			}
		}
		o.offset[i+1] = o.offset[i] + n
		if rule == BagInput && n > 0 {
			n = 1
		}
		buckets[n]++
	}
	o.blank = buckets[0]
	at := 0
	for n, x := range buckets {
		buckets[n] = at
		at += x
	}
	o.data = make([]int8, o.offset[m])
	for i := range m {
		word := o.data[o.offset[i]:o.offset[i+1]]
		n := len(word)
		if n > 0 {
			bagWord(word, src[i*k:(i+1)*k], rule >= BagSorted)
			if rule == BagInput {
				n = 1
			}
		}
		o.rows[buckets[n]] = uint16(i)
		buckets[n]++
	}
	if rule >= BagSequence {
		aux := make([]uint16, m-o.blank)
		for n := 1; n <= k; n++ {
			o.orderWords(buckets[n-1], buckets[n], n, aux)
		}
	}
	return o
}

func bagEqual(x, y []int8) bool {
	if len(x) != len(y) {
		return false
	}
	for i, v := range x {
		if v != y[i] {
			return false
		}
	}
	return true
}

func (o *bagOrder) end(i int, rule BagRule) int {
	j := i + 1
	if rule >= BagSequence {
		vals := o.word(i)
		for j < len(o.rows) && bagEqual(vals, o.word(j)) {
			j++
		}
	}
	return j
}

func bagRuns(dst []uint16, word []int8) int {
	count := 0
	for i := 0; i < len(word); {
		v := word[i]
		j := i + 1
		for j < len(word) && j-i < 256 && word[j] == v {
			j++
		}
		if dst != nil {
			dst[count] = uint16(uint8(v)) | uint16(j-i-1)<<8
		}
		count++
		i = j
	}
	return count
}

func bagPositions(dst []uint16, src, word []int8, sorted bool) {
	if !sorted {
		i := 0
		for j, v := range src {
			if v != 0 {
				dst[i] = uint16(j)
				i++
			}
		}
		return
	}
	var at [256]int
	for i, v := range word {
		if i == 0 || v != word[i-1] {
			at[uint8(v)] = i
		}
	}
	for j, v := range src {
		if v != 0 {
			d := uint8(v)
			dst[at[d]] = uint16(j)
			at[d]++
		}
	}
}

// TryBag4 represents every signed byte, including -128. Both kinds of
// index lie in [0,65535]. Empty rows are the initial permutation prefix
// and require no coefficient or count record.
func TryBag4(src []int8, m, k int, rule BagRule) *Bag4 {
	if !cutShape(src, m, k) || m > 65536 || rule > BagRuns {
		return nil
	}
	o := makeBagOrder(src, m, k, rule)
	d, t := 0, 0
	for i := o.blank; i < m; i = o.end(i, rule) {
		word := o.word(i)
		if rule == BagRuns {
			t += bagRuns(nil, word)
		} else {
			t += len(word)
		}
		d++
	}
	p := &Bag4{k: k, blank: o.blank, rows: o.rows, positions: make([]uint16, len(o.data)), header: make([]uint32, d)}
	if rule == BagRuns {
		p.runs = make([]uint16, t)
	} else {
		p.values = make([]int8, t)
	}
	g, x, at := 0, 0, 0
	for i := o.blank; i < m; {
		j := o.end(i, rule)
		word := o.word(i)
		n := len(word)
		if rule == BagRuns {
			n = bagRuns(p.runs[x:], word)
		} else {
			copy(p.values[x:], word)
		}
		p.header[g] = uint32(j-i-1)<<16 | uint32(n-1)
		g++
		x += n
		for _, r := range p.rows[i:j] {
			row := src[int(r)*k : (int(r)+1)*k]
			bagPositions(p.positions[at:at+len(word)], row, word, rule >= BagSorted)
			at += len(word)
		}
		i = j
	}
	return p
}

func (p *Bag4) valid(dst []int32, b []int8) bool {
	return p != nil && p.k > 0 && len(dst) == 4*len(p.rows) && len(b) == 4*p.k
}

func (p *Bag4) MulGo4(dst []int32, b []int8, _ []uint32) error {
	if !p.valid(dst, b) {
		return ErrShape
	}
	for _, r := range p.rows[:p.blank] {
		lanes{}.put(dst, int(r))
	}
	row, pos, at := p.blank, 0, 0
	for _, h := range p.header {
		n, f := 1+int(uint16(h)), 1+int(h>>16)
		for _, r := range p.rows[row : row+f] {
			var total lanes
			for i := at; i < at+n; i++ {
				var v int8
				count := 1
				if len(p.runs) > 0 {
					v = int8(p.runs[i])
					count += int(p.runs[i] >> 8)
				} else {
					v = p.values[i]
				}
				for _, x := range p.positions[pos : pos+count] {
					j := 4 * int(x)
					for q, w := range b[j : j+4] {
						total[q] += int32(v) * int32(w)
					}
				}
				pos += count
			}
			total.put(dst, int(r))
		}
		row += f
		at += n
	}
	return nil
}
