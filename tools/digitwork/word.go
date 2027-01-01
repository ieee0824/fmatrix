// Package digitwork contains research kernels for exact ternary products.
package digitwork

import "math/bits"

const (
	width   = 5
	tile    = 8
	entries = 122 // zero and positive balanced ternary codes for five trits
)

type group [tile]uint64

// Left is blocked along K. Each signed byte is an offset from the
// central code of a five-trit base-3 byte. The last block is zero-padded.
type Left struct {
	m, k, span int
	code       []int8
}

// Right packs consecutive columns. Within a tile the K groups are
// consecutive. Ordinary uint64 wraparound is part of the representation.
type Right struct {
	k, n, d, t       int
	bias, flag, mask uint64
	data             []group
	checks           []int // cumulative number of processed inner positions
	staged           bool  // widen the eight packed bytes before continuing
}

// NewLeft uses five-trit blocks with signed table lookup.
func NewLeft(a []int8, m, k int) *Left { return leftBlocks(a, m, k, width) }

// SingleLeft keeps each input coefficient separate as a control.
func SingleLeft(a []int8, m, k int) *Left { return leftBlocks(a, m, k, 1) }

func leftBlocks(a []int8, m, k, span int) *Left {
	if m <= 0 || k <= 0 || k > 2047 || len(a)%k != 0 || len(a)/k != m {
		panic("invalid left shape")
	}
	p := &Left{m: m, k: k, span: span, code: make([]int8, ((k+span-1)/span)*m)}
	for i := range m {
		for j := 0; j < k; j += span {
			c := 0
			for q := min(j+span, k) - 1; q >= j; q-- {
				x := a[i*k+q]
				if x < -1 || x > 1 {
					panic("non-ternary left")
				}
				c = 3*c + int(x)
			}
			p.code[j/span*m+i] = int8(c)
		}
	}
	return p
}

// NewRight takes bits per digit. Zero requests enough bits that no
// guard is ever required. Smaller radices are screened in the product.
func NewRight(b []int8, k, n, d int) *Right {
	if k < 1 || k > 2047 || n < 1 || len(b)%k != 0 || len(b)/k != n {
		panic("invalid right shape")
	}
	full := bits.Len(uint(k)) + 1
	if d == 0 {
		d = max(5, full)
	}
	if d < 5 || d > 16 {
		panic("unsupported digit width")
	}
	t := 64 / d
	r := &Right{k: k, n: n, d: d, t: t, mask: 1<<d - 1}
	var ones uint64
	for j := range t {
		ones |= uint64(1) << (d * j)
	}
	r.bias = ones << (d - 1)
	if d < full {
		// Keeping the trit blocks intact reduces the number of reads.
		// The first interval may be longer: it starts from exact zero.
		r.flag = r.bias
		r.bias >>= 1
		blocks := (k + width - 1) / width
		step := (1 << (d - 1)) / width
		first := step
		if blocks%step == 1 {
			first++
		}
		for q := first; q < blocks; q += step {
			r.checks = append(r.checks, q*width)
		}
		r.checks = append(r.checks, k)
	}
	tiles := (n + t*tile - 1) / (t * tile)
	r.data = make([]group, k*tiles)
	for i := range k {
		for j, v := range b[i*n:][:n] {
			if v < -1 || v > 1 {
				panic("non-ternary right")
			}
			g := j / t
			r.data[(g/tile)*k+i][g%tile] += uint64(v) << (d * (j % t))
		}
	}
	return r
}

// Scratch contains only the currently processed output tile and table.
// Reuse one Scratch serially for many different right operands.
type Scratch struct {
	table         [entries]group
	sum, aux, odd []group // aux holds either sticky failures or widened even digits
}

func (l *Left) Scratch() *Scratch {
	return &Scratch{sum: make([]group, l.m), aux: make([]group, l.m), odd: make([]group, l.m)}
}

// Each positive c with largest power p has a unique form p+r, where
// |r| <= (p-1)/2. Its value uses only coefficients already in the table.
func (s *Scratch) build(rows []group) {
	p := 1
	for _, row := range rows {
		s.table[p] = row
		for x := 1; x <= p/2; x++ {
			plus, minus, old := &s.table[p+x], &s.table[p-x], &s.table[x]
			for j := range tile {
				plus[j] = row[j] + old[j]
				minus[j] = row[j] - old[j]
			}
		}
		p *= 3
	}
}

func (s *Scratch) add(code []int8) {
	sum := s.sum[:len(code)]
	for i, c := range code {
		if c == 0 {
			continue
		}
		v := &sum[i]
		if c > 0 {
			a := &s.table[c]
			v[0] += a[0]
			v[1] += a[1]
			v[2] += a[2]
			v[3] += a[3]
			v[4] += a[4]
			v[5] += a[5]
			v[6] += a[6]
			v[7] += a[7]
		} else {
			a := &s.table[-c]
			v[0] -= a[0]
			v[1] -= a[1]
			v[2] -= a[2]
			v[3] -= a[3]
			v[4] -= a[4]
			v[5] -= a[5]
			v[6] -= a[6]
			v[7] -= a[7]
		}
	}
}

// If the lowest out-of-range digit exists, its biased value has the
// high bit set. Lower digits that passed cannot have altered it.
// After any failure the whole word is repaired once, at the very end.
func (s *Scratch) screen(r *Right) {
	bad := s.aux[:len(s.sum)]
	for i := range s.sum {
		v, b := &s.sum[i], &bad[i]
		for j := range tile {
			b[j] |= (v[j] + r.bias) & r.flag
		}
	}
}

// Reconstruct one group from the original codes and packed coefficients.
// No dense backup of either input or the output is needed.
func (l *Left) repair(dst []float32, row, slot int, right []group, r *Right) {
	clear(dst)
	const center = 121
	for k := 0; k < l.k; k += l.span {
		code := int(l.code[k/l.span*l.m+row]) + center
		for q := k; q < min(k+l.span, l.k); q++ {
			a := code%3 - 1
			code /= 3
			if a == 0 {
				continue
			}
			// A single input digit is in [-1,1]. Adding one
			// to each of them prevents any inter-digit carry.
			x := right[q][slot] + (r.flag >> (r.d - 1))
			for col := range dst {
				dst[col] += float32(a * (int(x&r.mask) - 1))
				x >>= r.d
			}
		}
	}
}

// Mul writes the full row-major integer result as exact binary32 values.
// It returns the number of words replaced by a direct product.
func (s *Scratch) Mul(dst []float32, l *Left, r *Right) int {
	if l.k != r.k || len(s.sum) != l.m || len(dst)%r.n != 0 || len(dst)/r.n != l.m {
		panic("product shape")
	}
	repairs := 0
	offset := int(r.bias & r.mask)
	for block := 0; block < len(r.data)/l.k; block++ {
		right := r.data[block*l.k:][:l.k]
		clear(s.sum)
		if r.flag != 0 {
			clear(s.aux)
		}
		checks := r.checks
		for q, k := 0, 0; k < l.k; q, k = q+1, k+l.span {
			end := min(l.k, k+l.span)
			if l.span == 1 {
				s.table[1] = right[k]
			} else {
				s.build(right[k:end])
			}
			s.add(l.code[q*l.m:][:l.m])
			if len(checks) > 0 && end == checks[0] {
				if r.staged {
					s.widen(k < stageLength)
					if end < l.k {
						clear(s.sum)
					}
				} else {
					s.screen(r)
				}
				checks = checks[1:]
			}
		}
		begin := block * tile * r.t
		if r.staged {
			s.storeWide(dst, r, begin)
			continue
		}
		for i := range l.m {
			row := dst[i*r.n:][:r.n]
			for j := 0; j < tile; j++ {
				col := begin + j*r.t
				if col >= r.n {
					break
				}
				out := row[col:min(r.n, col+r.t)]
				if r.flag != 0 && s.aux[i][j] != 0 {
					l.repair(out, i, j, right, r)
					repairs++
					continue
				}
				x := s.sum[i][j] + r.bias
				for u := range out {
					out[u] = float32(int(x&r.mask) - offset)
					x >>= r.d
				}
			}
		}
	}
	return repairs
}
