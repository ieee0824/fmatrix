//go:build !armprobe || tripleprobe

package indexpanel

// Triples stores exactly 16 distinct positions from 128 columns in
// 12 bytes, with seven or eight fixed table reads per row. Block-local
// triples, internal pairs, neighboring pairs and singles are disjoint
// within a row. Only the row words survive conversion.
type Triples struct {
	words []uint32
	reads int
}

const (
	triple8Half = 1364
	triple8Size = 5250
	triple7Half = 4200
	triple7Size = 12077
)

type tripleLayout struct {
	groups, half, single, total int
	start                       [11]int
	group                       [128]byte
	inner, cross, triples       [10]int
}

func choose2(n int) int { return n * (n - 1) / 2 }
func choose3(n int) int { return n * (n - 1) * (n - 2) / 6 }

// Both designs have an equal number of triples in the first and
// second half. Put pairs and singles in the intersection of two
// windows, one starting at zero, one at half.
func (q *tripleLayout) init(reads int, columns bool) {
	sizes := [10]int{12, 13, 13, 13, 13, 12, 13, 13, 13, 13}
	q.groups, q.half, q.total = 10, triple8Half, triple8Size
	if reads == 7 {
		sizes = [10]int{22, 21, 21, 21, 21, 22}
		q.groups, q.half, q.total = 6, triple7Half, triple7Size
	}
	at, t := q.half, 0
	for g, n := range sizes[:q.groups] {
		q.start[g+1] = q.start[g] + n
		if columns {
			for x := q.start[g]; x < q.start[g+1]; x++ {
				q.group[x] = byte(g)
			}
		}
		q.inner[g] = at
		at += choose2(n)
		if g == q.groups/2 {
			t = q.total - q.half
		}
		q.triples[g] = t
		t += choose3(n)
	}
	for i := 0; i < q.groups; i++ {
		j := i + 1
		if j == q.groups {
			if reads == 7 {
				break
			}
			j = 0
		}
		q.cross[i] = at
		at += sizes[i] * sizes[j]
	}
	q.single = at
}

// Edges are oriented in block order including the final-to-first
// edge on the cycle. Internal endpoints are strictly increasing.
func (q *tripleLayout) pair(a, b byte) uint32 {
	g, h := q.group[a], q.group[b]
	x, y := int(a)-q.start[g], int(b)-q.start[h]
	if g == h {
		return uint32(q.inner[g] + choose2(y) + x)
	}
	return uint32(q.cross[g] + y*(q.start[g+1]-q.start[g]) + x)
}

func (q *tripleLayout) triple(t [3]byte) uint32 {
	g := q.group[t[0]]
	s := q.start[g]
	return uint32(q.triples[g] + choose3(int(t[2])-s) + choose2(int(t[1])-s) + int(t[0]) - s)
}

func (q *tripleLayout) encode(row *[16]byte, reads int) [3]uint32 {
	var r [10][2]byte
	var count [10]int
	var triples [5][3]byte
	var singles [5]byte
	var pairs [8]uint32
	nt, ns, np := 0, 0, 0
	// Remove complete triples immediately. At most two positions
	// per block remain, already in sorted order.
	for _, v := range row {
		g := q.group[v]
		if count[g] == 2 {
			triples[nt] = [3]byte{r[g][0], r[g][1], v}
			nt++
			count[g] = 0
		} else {
			r[g][count[g]] = v
			count[g]++
		}
	}
	start := 0
	if reads == 8 {
		for i, n := range count {
			if n == 0 {
				start = i
				break
			}
		}
	}
	var carry byte
	pending := false
	for t := 0; t <= q.groups; t++ {
		i := start + t
		if i >= q.groups {
			i -= q.groups
		}
		if t == q.groups || count[i] == 0 {
			if pending {
				singles[ns] = carry
				ns++
				pending = false
			}
			continue
		}
		for _, v := range r[i][:count[i]] {
			if pending {
				pairs[np] = q.pair(carry, v)
				np++
			} else {
				carry = v
			}
			pending = !pending
		}
	}
	// Split a triple into its pair and singleton to consume one
	// extra slot. No dummy references and no type bits are needed.
	for nt+np+ns < reads {
		nt--
		v := triples[nt]
		pairs[np] = q.pair(v[0], v[1])
		singles[ns] = v[2]
		np++
		ns++
	}
	var lo, hi [4]uint32
	h := uint32(q.half)
	extra := 16 - 2*reads
	for i := range ns {
		x := q.triple(triples[extra+i])
		y := uint32(q.single) + uint32(singles[i])
		if x < h {
			lo[i], hi[i] = x, y-h
		} else {
			lo[i], hi[i] = y, x-h
		}
	}
	for i := 0; i+1 < np; i += 2 {
		lo[ns+i/2], hi[ns+i/2] = pairs[i], pairs[i+1]-h
	}
	if reads == 7 {
		// Two absolute 14-bit triple indices, two 13-bit pairs
		// of fields and a single 12-bit relative pair index.
		w := q.triple(triples[0]) | q.triple(triples[1])<<14
		p := pairs[np-1] - h
		return [3]uint32{w, lo[0] | lo[1]<<13 | p<<26, p>>6 | hi[0]<<6 | hi[1]<<19}
	}
	return [3]uint32{lo[0] | lo[1]<<12 | lo[2]<<24,
		lo[2]>>8 | lo[3]<<4 | hi[0]<<16 | hi[1]<<28,
		hi[1]>>4 | hi[2]<<8 | hi[3]<<20}
}

func PackTriples(cols []byte, m, k, d, reads int) (*Triples, error) {
	if k != 128 || d != 16 || (reads != 7 && reads != 8) || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	var q tripleLayout
	q.init(reads, true)
	f := &Triples{words: make([]uint32, 3*m), reads: reads}
	for i := range m {
		w := q.encode((*[16]byte)(cols[16*i:]), reads)
		copy(f.words[3*i:], w[:])
	}
	return f, nil
}

func (f *Triples) Bytes() int { return 4 * len(f.words) }
func (f *Triples) WorkLen4() int {
	if f.reads == 7 {
		return 2 * triple7Size
	}
	return 2 * triple8Size
}

func tripleIDs(words []uint32, reads int) [8]uint32 {
	a, b, c := words[0], words[1], words[2]
	if reads == 7 {
		return [8]uint32{a & 16383, a >> 14 & 16383, b & 8191, b >> 13 & 8191,
			triple7Half + (b>>26 | c<<6&4095), triple7Half + (c >> 6 & 8191), triple7Half + (c >> 19)}
	}
	return [8]uint32{a & 4095, a >> 12 & 4095, a>>24 | b<<8&4095, b >> 4 & 4095,
		triple8Half + (b >> 16 & 4095), triple8Half + (b>>28 | c<<4&4095), triple8Half + (c >> 8 & 4095), triple8Half + (c >> 20)}
}

func (f *Triples) fill(w []uint32, b []int8, native bool) {
	var q tripleLayout
	q.init(f.reads, false)
	if native {
		tripleSingles(&w[2*q.single], &b[0])
		for g := range q.groups {
			x, n := q.start[g], q.start[g+1]-q.start[g]
			quotaFill(&w[2*q.inner[g]], &b[4*x], &b[4*(x+1)], n-1, 1, 1)
			// For z within a block the preceding pairs form exactly
			// the first C(z,2) entries of that block's triangle.
			tripleBlock(&w[2*q.triples[g]], &w[2*q.inner[g]], &b[4*(x+2)], n)
			if q.cross[g] != 0 {
				j := g + 1
				if j == q.groups {
					j = 0
				}
				quotaFill(&w[2*q.cross[g]], &b[4*x], &b[4*q.start[j]], q.start[j+1]-q.start[j], n, 0)
			}
		}
		return
	}
	for i := range 128 {
		for c := 0; c < 4; c += 2 {
			w[2*(q.single+i)+c/2] = uint32(uint16(int16(b[4*i+c]))) | uint32(uint16(int16(b[4*i+c+1])))<<16
		}
	}
	add := func(dst, a, v int) {
		for c := range 2 {
			u := w[2*a+c]
			lo := int16(u) + int16(b[4*v+2*c])
			hi := int16(u>>16) + int16(b[4*v+2*c+1])
			w[2*dst+c] = uint32(uint16(lo)) | uint32(uint16(hi))<<16
		}
	}
	for g := range q.groups {
		x, n := q.start[g], q.start[g+1]-q.start[g]
		p := q.inner[g]
		for y := 1; y < n; y++ {
			for i := range y {
				add(p, q.single+x+i, x+y)
				p++
			}
		}
		t := q.triples[g]
		for z := 2; z < n; z++ {
			for i := range choose2(z) {
				add(t, q.inner[g]+i, x+z)
				t++
			}
		}
		if q.cross[g] != 0 {
			j := g + 1
			if j == q.groups {
				j = 0
			}
			p = q.cross[g]
			for y := q.start[j]; y < q.start[j+1]; y++ {
				for i := range n {
					add(p, q.single+x+i, y)
					p++
				}
			}
		}
	}
}

func (f *Triples) rows(dst []int32, work []uint32, native bool) {
	if native {
		if f.reads == 8 {
			tripleEight(&dst[0], &f.words[0], &work[0], len(f.words)/3)
		} else {
			tripleSeven(&dst[0], &f.words[0], &work[0], len(f.words)/3)
		}
		return
	}
	for i := 0; i < len(f.words); i += 3 {
		ids := tripleIDs(f.words[i:], f.reads)
		var sum [4]int32
		for _, v := range ids[:f.reads] {
			for j := range 4 {
				sum[j] += int32(int16(work[2*int(v)+j/2] >> (16 * (j & 1))))
			}
		}
		copy(dst, sum[:])
		dst = dst[4:]
	}
}

func (f *Triples) Mul4(dst []int32, b []int8, work []uint32) error {
	if f == nil || len(f.words) == 0 || len(dst) != 4*(len(f.words)/3) || len(b) != 512 || len(work) < f.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	f.fill(work, b, native)
	f.rows(dst, work, native)
	return nil
}
