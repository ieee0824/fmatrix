package digitwork

import "math/bits"

// ResidueLeft holds an M by K ternary matrix in groups of eight entries.
// With H = ceil(M/3), rows i, i+H and i+2H form a triple. Absent rows
// are zero. Only the first two rows in each triple need modular products.
type ResidueLeft struct {
	m, k, h int
	mod     [2]int
	code    []residueByte // K block first, then original row
	plan    []residueRow
	support []uint64 // optional row-major masks
}

type residueByte struct {
	nz, neg uint8
}

type residueRow struct {
	weight [3]int
	b, c   int
	margin int
	limit  int64
}

// ResidueRight stores K by N ternary data, 64 adjacent columns per word.
// Its representation is independent of the requested moduli.
type ResidueRight struct {
	k, n, tiles int
	words       []residueWord // column tile first, then K
	support     []uint64      // optional column-major masks
}

type residueWord struct {
	nz, neg uint64
}

func residueMod(m int) bool { return m == 2 || m == 4 }

// NewResidueLeft copies the row-major input, counts the nonzeros, and
// chooses the two odd radices for each triple. Each modulus is 2 or 4.
// K <= 2^24 ensures that every output integer fits exactly in float32.
func NewResidueLeft(a []int8, m, k, lowMod, midMod int) *ResidueLeft {
	if m < 1 || k < 1 || k > 1<<24 || len(a)%k != 0 || len(a)/k != m {
		panic("invalid residue left shape")
	}
	if !residueMod(lowMod) || !residueMod(midMod) {
		panic("unsupported residue modulus")
	}
	h := 1 + (m-1)/3
	l := &ResidueLeft{
		m: m, k: k, h: h, mod: [2]int{lowMod, midMod},
		code: make([]residueByte, m*((k+7)/8)), plan: make([]residueRow, h),
	}
	for i := range m {
		weight := 0
		for start := 0; start < k; start += 8 {
			var code residueByte
			for j, x := range a[i*k+start : i*k+min(k, start+8)] {
				if x < -1 || x > 1 {
					panic("non-ternary residue left")
				}
				if x != 0 {
					code.nz |= 1 << j
					weight++
				}
				if x < 0 {
					code.neg |= 1 << j
				}
			}
			l.code[(start/8)*m+i] = code
		}
		l.plan[i%h].weight[i/h] = weight
	}
	for i := range l.plan {
		l.plan[i].choose(k, l.mod)
	}
	return l
}

// Select the largest margin for which |x|,|y|,|h| <= margin suffices.
// The cap keeps every packed leaf <= 1+4095+4095^2 < 2^24. If even
// zero fails, the same per-output tests and direct repairs still apply.
func (p *residueRow) choose(k int, mod [2]int) {
	bases := func(s int) (int, int) {
		b := max(3, ((p.weight[0]+s)/mod[0]+1)|1)
		c := max(3, ((p.weight[1]+s)/mod[1]+1)|1)
		return b, c
	}
	cost := func(s, b, c int) int64 {
		return int64(p.weight[0]+s) + int64(b)*(int64(p.weight[1]+s)+int64(c)*int64(p.weight[2]+s))
	}
	lo, hi := -1, k+1
	for hi-lo > 1 {
		s := (lo + hi) / 2
		b, c := bases(s)
		if b <= 4095 && c <= 4095 && cost(s, b, c) <= 1<<25 {
			lo = s
		} else {
			hi = s
		}
	}
	p.margin = lo
	b, c := bases(max(0, lo))
	p.b, p.c = min(4095, b), min(4095, c)
	p.limit = 1<<25 - cost(0, p.b, p.c)
}

// Radix reports the two bases and the guaranteed common margin for a
// zero-based packed row. A negative margin gives no blanket guarantee.
func (l *ResidueLeft) Radix(i int) (b, c, margin int) {
	p := &l.plan[i]
	return p.b, p.c, p.margin
}

func (l *ResidueLeft) value(row, k int) int {
	if row >= l.m {
		return 0
	}
	x := l.code[(k/8)*l.m+row]
	return int((x.nz>>(k&7))&1) - 2*int((x.neg>>(k&7))&1)
}

// Pack writes the H by K left operand of the main product. Multiply it
// by the original right operand using the integer addition tree described
// in docs/POST_BOUND.md, then pass the H by N measurements to Recover.
func (l *ResidueLeft) Pack(dst []float32) {
	if len(dst) != l.h*l.k {
		panic("residue packed shape")
	}
	for i, p := range l.plan {
		for k := range l.k {
			x, y, h := l.value(i, k), l.value(i+l.h, k), l.value(i+2*l.h, k)
			dst[i*l.k+k] = float32(x + p.b*(y+p.c*h))
		}
	}
}

// NewResidueRight copies a row-major ternary matrix. Unused bits in the
// last column tile are zero, including for negative input coefficients.
func NewResidueRight(b []int8, k, n int) *ResidueRight {
	if k < 1 || k > 1<<24 || n < 1 || len(b)%k != 0 || len(b)/k != n {
		panic("invalid residue right shape")
	}
	r := &ResidueRight{k: k, n: n, tiles: 1 + (n-1)/64}
	r.words = make([]residueWord, r.tiles*k)
	for q := range k {
		for j, x := range b[q*n:][:n] {
			if x < -1 || x > 1 {
				panic("non-ternary residue right")
			}
			w := &r.words[(j/64)*k+q]
			if x != 0 {
				w.nz |= 1 << (j & 63)
			}
			if x < 0 {
				w.neg |= 1 << (j & 63)
			}
		}
	}
	return r
}

// PrepareSupport optionally builds row masks before sharing the operand.
// Call on both operands to try tighter bounds before direct repairs.
func (l *ResidueLeft) PrepareSupport() {
	if l.support != nil {
		return
	}
	width := (l.k + 63) / 64
	l.support = make([]uint64, l.m*width)
	for q := 0; q < (l.k+7)/8; q++ {
		for i, x := range l.code[q*l.m:][:l.m] {
			l.support[i*width+q/8] |= uint64(x.nz) << (8 * (q & 7))
		}
	}
}

// PrepareSupport optionally builds column masks before sharing the operand.
func (r *ResidueRight) PrepareSupport() {
	if r.support != nil {
		return
	}
	width := (r.k + 63) / 64
	r.support = make([]uint64, r.n*width)
	for tile := range r.tiles {
		for k, w := range r.words[tile*r.k:][:r.k] {
			for v := w.nz; v != 0; v &= v - 1 {
				j := 64*tile + bits.TrailingZeros64(v)
				r.support[j*width+k/64] |= 1 << (k & 63)
			}
		}
	}
}

// ResidueTables caches all right-hand subset sums. Modulo-four tables
// also supply parity. A streamed product can omit this allocation.
type ResidueTables struct {
	right  *ResidueRight
	lo, hi []uint64
}

// For a partial K block, higher bits in all left indices are zero.
// Only table entries 0 through 2^len(src)-1 need to be initialized.
func buildResidueTable(lo, hi []uint64, src []residueWord) {
	lo[0] = 0
	if hi != nil {
		hi[0] = 0
	}
	for bit, w := range src {
		p := 1 << bit
		lo[p] = w.nz
		if hi == nil {
			for i := 1; i < p; i++ {
				lo[p+i] = lo[i] ^ w.nz
			}
			continue
		}
		hi[p] = w.neg
		for i := 1; i < p; i++ {
			lo[p+i] = lo[i] ^ w.nz
			hi[p+i] = hi[i] ^ w.neg ^ (lo[i] & w.nz)
		}
	}
}

// Tables prepares all (column tile, K block) tables for repeated use.
func (r *ResidueRight) Tables(mod int) *ResidueTables {
	if !residueMod(mod) {
		panic("unsupported residue modulus")
	}
	blocks := (r.k + 7) / 8
	t := &ResidueTables{right: r, lo: make([]uint64, r.tiles*blocks*256)}
	if mod == 4 {
		t.hi = make([]uint64, len(t.lo))
	}
	for tile := range r.tiles {
		src := r.words[tile*r.k:][:r.k]
		for q := range blocks {
			lo, hi := t.block(tile*blocks + q)
			buildResidueTable(lo, hi, src[q*8:min(q*8+8, r.k)])
		}
	}
	return t
}

func (t *ResidueTables) block(i int) (lo, hi []uint64) {
	lo = t.lo[i*256:][:256]
	if t.hi != nil {
		hi = t.hi[i*256:][:256]
	}
	return lo, hi
}

type residueLayer struct {
	rows   int
	lo, hi []uint64
}

// ResiduePlanes owns reusable output buffers. The inputs and cached
// tables may be shared. Use one set of output buffers per goroutine.
type ResiduePlanes struct {
	left  *ResidueLeft
	right *ResidueRight
	layer [2]residueLayer
	ready bool
}

// NewResiduePlanes allocates one or two bit planes per checked row.
func NewResiduePlanes(l *ResidueLeft, r *ResidueRight) *ResiduePlanes {
	if l.k != r.k {
		panic("residue inner dimension")
	}
	p := &ResiduePlanes{left: l, right: r}
	for j := range p.layer {
		d := &p.layer[j]
		d.rows = min(l.h, l.m-j*l.h)
		d.lo = make([]uint64, d.rows*r.tiles)
		if l.mod[j] == 4 {
			d.hi = make([]uint64, len(d.lo))
		}
	}
	return p
}

// Mul computes the exact low and middle products modulo their chosen
// moduli. Pass nil to build one temporary table at a time, or a cache
// built from the same right operand. No dense auxiliary product is used.
func (p *ResiduePlanes) Mul(t *ResidueTables) {
	l, r := p.left, p.right
	four := l.mod[0] == 4 || l.mod[1] == 4
	if t != nil && (t.right != r || (four && t.hi == nil)) {
		panic("incompatible residue table")
	}
	var tmp [512]uint64
	blocks := (l.k + 7) / 8
	for j := range p.layer {
		clear(p.layer[j].lo)
		clear(p.layer[j].hi)
	}
	for tile := range r.tiles {
		src := r.words[tile*r.k:][:r.k]
		for q := range blocks {
			var lo, hi []uint64
			if t == nil {
				lo = tmp[:256]
				if four {
					hi = tmp[256:]
				}
				buildResidueTable(lo, hi, src[8*q:min(r.k, 8*q+8)])
			} else {
				lo, hi = t.block(tile*blocks + q)
			}
			for side := range p.layer {
				d := &p.layer[side]
				code := l.code[q*l.m+side*l.h:][:d.rows]
				a := d.lo[tile*d.rows:][:d.rows]
				if l.mod[side] == 2 {
					for i, x := range code {
						a[i] ^= lo[x.nz]
					}
					continue
				}
				b := d.hi[tile*d.rows:][:d.rows]
				for i, x := range code {
					v := lo[x.nz]
					// A = nz - 2*neg. The negative subset contributes
					// only its parity to the upper bit modulo four.
					b[i] ^= hi[x.nz] ^ lo[x.neg] ^ (a[i] & v)
					a[i] ^= v
				}
			}
		}
	}
	p.ready = true
}

func (d *residueLayer) at(i, j int) int {
	idx, shift := (j/64)*d.rows+i, j&63
	x := (d.lo[idx] >> shift) & 1
	if d.hi != nil {
		x |= ((d.hi[idx] >> shift) & 1) << 1
	}
	return int(x)
}

// At returns a nonnegative residue for an original low or middle row.
func (p *ResiduePlanes) At(row, col int) int {
	if !p.ready || row < 0 || row >= min(p.left.m, 2*p.left.h) || col < 0 || col >= p.right.n {
		panic("invalid residue access")
	}
	return p.layer[row/p.left.h].at(row%p.left.h, col)
}

// z is the exact quotient after all lower digits have been removed.
// The radix is odd and is its own inverse modulo 2 and 4. Lift z mod b
// to the known residue modulo m, then check uniqueness in [-w,w].
func residueDigit(z, b, m, residue, w int) (int, bool) {
	j := (((residue - z) & (m - 1)) * b) & (m - 1)
	period := m * b
	x := (z + b*j) % period
	if x > period/2 {
		x -= period
	}
	if x < -period/2 {
		x += period
	}
	mag := max(x, -x)
	return x, mag <= w && w+mag < period
}

// A direct repair reads the original ternary coefficients from both
// packed operands. No copy of either dense input is required.
func (p *ResiduePlanes) dot(i, j int) int {
	l, r := p.left, p.right
	y := r.words[(j/64)*r.k:][:r.k]
	mask := uint64(1) << (j & 63)
	sum := 0
	for start := 0; start < l.k; start += 8 {
		a := l.code[(start/8)*l.m+i]
		for v := a.nz; v != 0; v &= v - 1 {
			k := bits.TrailingZeros8(v)
			b := y[start+k]
			if b.nz&mask != 0 {
				if (a.neg&(1<<k) != 0) != (b.neg&mask != 0) {
					sum--
				} else {
					sum++
				}
			}
		}
	}
	return sum
}

func (p *ResiduePlanes) overlap(i, j int) int {
	n := (p.left.k + 63) / 64
	x := p.left.support[i*n:][:n]
	y := p.right.support[j*n:][:n]
	w := 0
	for q, a := range x {
		w += bits.OnesCount64(a & y[q])
	}
	return w
}

// ResidueRepairs separates uncertified packed measurements from ambiguous
// digits in certified measurements. Support counts full row/column mask
// intersections, and DirectDots counts actual scalar dots.
type ResidueRepairs struct {
	Main, Low, Middle, Support, DirectDots int
}

// Recover writes M by N exact integer results in original row order.
// measured must be the H by N product of Pack and the same B, computed
// with exact integer leaves and a monotone binary32 addition tree.
// This is an arithmetic certificate, not a check for unrelated inputs.
func (p *ResiduePlanes) Recover(dst, measured []float32) ResidueRepairs {
	l, r := p.left, p.right
	if !p.ready || len(dst)%r.n != 0 || len(dst)/r.n != l.m ||
		len(measured)%r.n != 0 || len(measured)/r.n != l.h {
		panic("unprepared residue product or invalid output shape")
	}
	var stats ResidueRepairs
	support := l.support != nil && r.support != nil
	for i, row := range l.plan {
		for j, v := range measured[i*r.n:][:r.n] {
			valid := v >= -(1<<24) && v <= 1<<24 && float32(int(v)) == v
			w := row.weight
			tight := false
			if valid {
				mag := int64(max(int(v), -int(v)))
				valid = mag <= row.limit
				if !valid && support {
					for d := 0; d < 3 && i+d*l.h < l.m; d++ {
						w[d] = p.overlap(i+d*l.h, j)
						stats.Support++
					}
					tight = true
					valid = mag+int64(w[0])+int64(row.b)*(int64(w[1])+int64(row.c)*int64(w[2])) <= 1<<25
				}
			}
			if !valid {
				stats.Main++
				for q := i; q < l.m; q += l.h {
					dst[q*r.n+j] = float32(p.dot(q, j))
					stats.DirectDots++
				}
				continue
			}
			z := int(v)
			res := p.layer[0].at(i, j)
			x, ok := residueDigit(z, row.b, l.mod[0], res, w[0])
			if !ok && support && !tight {
				stats.Support++
				x, ok = residueDigit(z, row.b, l.mod[0], res, p.overlap(i, j))
			}
			if !ok {
				x = p.dot(i, j)
				stats.Low++
				stats.DirectDots++
			}
			dst[i*r.n+j] = float32(x)
			if i+l.h >= l.m {
				continue
			}
			z = (z - x) / row.b
			res = p.layer[1].at(i, j)
			y, ok := residueDigit(z, row.c, l.mod[1], res, w[1])
			if !ok && support && !tight {
				stats.Support++
				y, ok = residueDigit(z, row.c, l.mod[1], res, p.overlap(i+l.h, j))
			}
			if !ok {
				y = p.dot(i+l.h, j)
				stats.Middle++
				stats.DirectDots++
			}
			dst[(i+l.h)*r.n+j] = float32(y)
			if i+2*l.h < l.m {
				dst[(i+2*l.h)*r.n+j] = float32((z - y) / row.c)
			}
		}
	}
	return stats
}
