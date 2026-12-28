//go:build !armprobe || (claspprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import "fmatrix/internal/arbor"

// PackClasp constructs exactly PackRibbon's RibbonCross stream. Only the
// decisions for ambiguous same-width intervals require dynamic programming.
// The dictionary, the order of the rows and the product kernel do not change.
func PackClasp(a []int8, m, k int, r *arbor.Recipe, hint int) (*Ribbon, error) {
	if m > (int(^uint(0)>>1)-512)/700 {
		return nil, ErrShape
	}
	p, err := PackSprout(a, m, k, SproutSized, r, hint)
	if err != nil {
		return nil, err
	}
	saved, signed := claspMark(p)
	if saved != 0 {
		p.data = claspWrite(p, saved)
	}
	return &Ribbon{*p, signed}, nil
}

// Number of identical rows (up to 255) at which a repeat is mandatory.
// The inequalities, including the tie order, are proved in docs/CLASP.md.
var claspCut = [...]int{0, 4, 3, 3, 2, 2, 2, 2, 2}

// Each interval has the same number of aligned ID bytes and the same
// number of suffix bytes per row. hi is the index of the first header.
// Only header bytes may be overwritten until the final pass.
type claspSpan struct {
	data      []byte
	lo, hi    int
	w, stride int
}

func (s *claspSpan) same(i int) bool {
	k := s.w &^ 3
	x := s.lo + k*i
	for j := 0; j < k; j++ {
		if s.data[x+j] != s.data[x+j-k] {
			return false
		}
	}
	y := s.hi - i*s.stride
	for j := 1; j < s.stride; j++ {
		if s.data[y-j] != s.data[y-j+s.stride] {
			return false
		}
	}
	return true
}

func claspLine(w, n int) byte {
	if n == 1 && w < 4 {
		return byte(w)
	}
	if w&3 != 0 && (n*w)&3 == 0 {
		return byte(-43 - 2*(w-1) - (n/2 - 1))
	}
	return byte(-2 - 4*(w-1) - (n - 1))
}

// Store the repeat count in the *second header*, not in the first row's
// tail. All IDs are then available for comparison and for unsigned rollback.
func (s *claspSpan) repeat(i, n int) int {
	h := s.hi - i*s.stride
	s.data[h] = byte(-34 - s.w)
	s.data[h-s.stride] = byte(n)
	return (n-1)*(s.w+1) - 1
}

// The final ordinary row wins ties. Among repeats, the longest final
// one wins. This distinguishes e.g. 257 equal rows from greedy's 255+2.
func (s *claspSpan) empty(n int) (saved int) {
	i := 0
	if r := n % 255; r > 1 {
		saved += s.repeat(0, r)
		i = r
	}
	for ; i+255 <= n; i += 255 {
		saved += s.repeat(i, 255)
	}
	return saved
}

func (s *claspSpan) gap(a, b int, ambiguous bool) (saved int) {
	if a == b {
		return 0
	}
	if ambiguous {
		return s.dp(a, b)
	}
	if b-a >= 4 {
		h := claspLine(s.w, 4)
		for ; a+4 <= b; a += 4 {
			s.data[s.hi-a*s.stride] = h
			saved += 3
		}
	}
	if a < b {
		s.data[s.hi-a*s.stride] = claspLine(s.w, b-a)
		saved += b - a - 1
	}
	return saved
}

// At most 255 previous costs can be referenced. Store the winning
// ordinary/line length in the corresponding input header. Zero means
// "longest equal suffix", recovered during backtracking from the IDs.
func (s *claspSpan) dp(a, b int) (saved int) {
	var price [5]int
	for n := 1; n <= 4; n++ {
		price[n], _ = ribGroup(n, s.w, true)
	}
	price[1] = min(price[1], normalCost(s.w))
	var cost [256]int
	run := 1
	for j := 1; j <= b-a; j++ {
		i := a + j - 1
		best, n := cost[(j-1)&255]+price[1], 1
		for l := 2; l <= min(j, 4); l++ {
			if c := cost[(j-l)&255] + price[l]; c < best {
				best, n = c, l
			}
		}
		if j > 1 && s.same(i) {
			run = min(run+1, 255)
			if c := cost[(j-run)&255] + 14 + ribUnits(s.w) + 3*run; c < best {
				best, n = c, 0
			}
		} else {
			run = 1
		}
		cost[j&255] = best
		s.data[s.hi-i*s.stride] = byte(n)
	}
	for j := b; j > a; {
		n := int(s.data[s.hi-(j-1)*s.stride])
		if n == 0 {
			n = 2
			for n < 255 && j-n > a && s.same(j-n) {
				n++
			}
			saved += s.repeat(j-n, n)
		} else {
			s.data[s.hi-(j-n)*s.stride] = claspLine(s.w, n)
			saved += n - 1
		}
		j -= n
	}
	return saved
}

// Scan a same-width interval and compare adjacent encodings in situ.
// Only gaps containing a short or overlong repeat need the recurrence.
func (s *claspSpan) mark(left int) (n, saved int) {
	w := s.w
	n = 1
	if w == 0 {
		for n < left && s.data[s.hi-n] == 0 {
			n++
		}
		return n, s.empty(n)
	}
	a, ambiguous := 0, false
	// Most pairs of equal width differ in the very first ID. It lies
	// in the low stream for w>=4 and just under the header otherwise.
	first, step := s.hi-1, -s.stride
	if w >= 4 {
		first, step = s.lo, w&^3
	}
	for n < left && s.data[s.hi-n*s.stride] == byte(w) {
		pos := first + n*step
		if s.data[pos] != s.data[pos-step] || (w != 1 && !s.same(n)) {
			n++
			continue
		}
		i := n - 1
		n++
		for n < left && s.data[s.hi-n*s.stride] == byte(w) && s.same(n) {
			n++
		}
		if n-i >= claspCut[w] && n-i <= 255 {
			saved += s.gap(a, i, ambiguous)
			saved += s.repeat(i, n-i)
			a, ambiguous = n, false
		} else {
			ambiguous = true
		}
	}
	return n, saved + s.gap(a, n, ambiguous)
}

// If the very last row has 128 terms we must still return the original
// unsigned QuadsJump data. Even skipped DP headers are restored.
func claspRestore(data []byte, stop int) {
	for hi := len(data) - 1; hi > stop; {
		kind, n, w := ribDecode(data[hi])
		stride := 1 + (w & 3)
		if kind == ribCopy {
			n = int(data[hi-stride])
		}
		for range n {
			data[hi] = byte(w)
			hi -= stride
		}
	}
}

func claspMark(p *Quads) (int, bool) {
	lo, hi, saved := p.start, len(p.data)-1, 0
	for left := p.m; left > 0; {
		w := int(p.data[hi])
		if w >= 128 {
			claspRestore(p.data, hi)
			return 0, false
		}
		stride := 1 + (w & 3)
		n := 1
		if w <= 8 && left > 1 && p.data[hi-stride] == byte(w) {
			s := claspSpan{p.data, lo, hi, w, stride}
			var reduced int
			n, reduced = s.mark(left)
			saved += reduced
		} else if w >= 4 && w <= 8 {
			// Width changes on the very next row: the signed single
			// saves one instruction at w=4..7 and three at w=8.
			p.data[hi] = claspLine(w, 1)
		}
		lo += n * (w &^ 3)
		hi -= n * stride
		left -= n
	}
	if lo != hi+1 {
		panic("clasp input boundary")
	}
	return saved, true
}

// Up to three unaligned bytes. A dynamic-length copy here issues a
// runtime.memmove call per row in the ARMv6 build.
func claspSuffix(dst []byte, top int, src []byte, hi, r int) int {
	for j := 1; j <= r; j++ {
		top--
		dst[top] = src[hi-j]
	}
	return top
}

// The input headers now describe how many rows to consume from each
// original stream. Coalesce unchanged words (including the prefix) and
// runs of ordinary/singleton suffixes into bulk copies. A distinct result
// buffer is needed here: a cross may insert words before unconsumed IDs.
func claspWrite(p *Quads, saved int) []byte {
	src := p.data
	dst := make([]byte, len(src)-saved)
	lo, hi := p.start, len(src)-1
	front, back := 0, len(src)
	out, top := 0, len(dst)
	for left := p.m; left > 0; {
		tag := src[hi]
		if tag < 128 {
			lo += int(tag &^ 3)
			hi -= 1 + int(tag&3)
			left--
			continue
		}
		kind, n, w := ribDecode(tag)
		k, r := w&^3, w&3
		stride := 1 + r
		if n == 1 {
			lo += k
			hi -= stride
			left--
			continue
		}
		// Copy through the first header, which is already the right tag.
		if back == hi+1 {
			top--
			dst[top] = tag
		} else {
			top -= back - hi
			copy(dst[top:], src[hi:back])
		}
		switch kind {
		case ribCopy:
			n = int(src[hi-stride])
			top--
			dst[top] = byte(n)
			top = claspSuffix(dst, top, src, hi, r)
			hi -= n * stride
			if k != 0 {
				out += copy(dst[out:], src[front:lo+k])
				lo += n * k
				front = lo
			}
		case ribAcross:
			if front != lo {
				out += copy(dst[out:], src[front:lo])
			}
			for range n {
				if k != 0 {
					// A straddling row has width at most seven.
					// Its low part is exactly four bytes when nonempty.
					copy(dst[out:out+4], src[lo:lo+4])
					out += 4
					lo += 4
				}
				for j := 1; j <= r; j++ {
					dst[out] = src[hi-j]
					out++
				}
				hi -= stride
			}
			front = lo
		default:
			lo += n * k
			if r == 0 {
				hi -= n
			} else {
				for range n {
					top = claspSuffix(dst, top, src, hi, r)
					hi -= stride
				}
			}
		}
		back = hi + 1
		left -= n
	}
	if lo != hi+1 || top-out != back-front {
		panic("clasp output boundary")
	}
	copy(dst[out:top], src[front:back])
	return dst
}
