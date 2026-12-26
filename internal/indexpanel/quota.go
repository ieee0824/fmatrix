//go:build !armprobe || quotaprobe

package indexpanel

// Quota encodes exactly 16 distinct positions out of 128 in three words.
// Only the row words are retained. The caller supplies a fresh or reused
// pair table for each product, in addition to the original right operand.
type Quota struct {
	words []uint32
	pairs int
}

// quotaRun represents consecutive rows of a triangular or rectangular
// table. Row i combines B[y+i] with B[x:x+width+i*step].
type quotaRun struct{ x, y, rows, width, step int }

// The short prefix consists of both half triangles of every group.
// The suffix consists of the rectangles crossing the middle of a group.
func quotaRuns(pairs int, runs *[21]quotaRun) int {
	g, width, larger := 5, 25, 3
	if pairs == 5 {
		g, width, larger = 7, 18, 2
	}
	x := 0
	for i := range g {
		w := width
		if i < larger {
			w++
		}
		l := (w + 1) / 2
		runs[i*2] = quotaRun{x, x + 1, l - 1, 1, 1}
		runs[i*2+1] = quotaRun{x + l, x + l + 1, w - l - 1, 1, 1}
		runs[2*g+i] = quotaRun{x, x + l, w - l, l, 0}
		x += w
	}
	return 3 * g
}

type quotaIndex struct {
	group, half  [128]byte
	inner, cross [128]int
}

// For x < y, rank is x plus a bias depending only on y and which
// side of the midpoint x occupies. No quadratic inverse map is needed.
func (q *quotaIndex) build(pairs int) {
	var runs [21]quotaRun
	n := quotaRuns(pairs, &runs)
	at := 0
	for _, run := range runs[:n] {
		if run.step == 0 {
			for j := run.x; j < run.y+run.rows; j++ {
				q.group[j] = byte(run.x)
			}
		} else {
			q.half[run.x] = byte(run.x)
		}
		for i := range run.rows {
			y := run.y + i
			if run.step == 1 {
				q.half[y] = byte(run.x)
				q.inner[y] = at - run.x
			} else {
				q.cross[y] = at - run.x
			}
			at += run.width + i*run.step
		}
	}
}

// The residual is still sorted. At most one position per group can
// remain unpaired if the full greedy scan is needed.
func (q *quotaIndex) take(row []byte, out []uint32, start *[128]byte) []byte {
	read, write := 0, 0
	for len(out) != 0 {
		x, y := row[read], row[read+1]
		if x < start[y] {
			row[write] = x
			write++
			read++
			continue
		}
		bias := q.inner[y]
		if x < q.half[y] {
			bias = q.cross[y]
		}
		out[0] = uint32(bias + int(x))
		out = out[1:]
		read += 2
	}
	return row[:write+copy(row[write:], row[read:])]
}

// PackQuota takes the same sorted input as DirectPositions, with k=128,
// d=16. For pairs=5 or 6 the two greedy scans always succeed. The first
// selects pairs within halves, the second within whole groups.
func PackQuota(cols []byte, m, k, d, pairs int) (*Quota, error) {
	if k != 128 || d != 16 || (pairs != 5 && pairs != 6) || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	var q quotaIndex
	q.build(pairs)
	p := &Quota{words: make([]uint32, 3*m), pairs: pairs}
	for i := range m {
		var row [16]byte
		var a [6]uint32
		copy(row[:], cols[16*i:16*i+16])
		s := q.take(row[:], a[:pairs-4], &q.half)
		s = q.take(s, a[pairs-4:pairs], &q.group)
		w := p.words[3*i : 3*i+3]
		// 10+11+11. In the six-pair case both short codes come first.
		w[0] = a[0] | a[2]<<10 | a[3]<<21
		if pairs == 6 {
			w[1] = a[1] | a[4]<<10 | a[5]<<21
			w[2] = uint32(s[0]) | uint32(s[1])<<8 | uint32(s[2])<<16 | uint32(s[3])<<24
		} else {
			// 11+7+7+7.
			w[1] = a[1] | uint32(s[0])<<11 | uint32(s[1])<<18 | uint32(s[2])<<25
			w[2] = a[4] | uint32(s[3])<<11 | uint32(s[4])<<18 | uint32(s[5])<<25
		}
	}
	return p, nil
}

func (p *Quota) Bytes() int { return 4 * len(p.words) }
func (p *Quota) WorkLen4() int {
	if p.pairs == 5 {
		return 2 * 1107
	}
	return 2 * 1575
}

// Each table entry holds four signed halfwords. The pure Go path stores
// lanes (0,1) and (2,3) packed from low to high. ARM1176 may use a private
// interleaved layout when both table construction and reduction use DSP.
func (p *Quota) fill(work []uint32, b []int8, native bool) {
	var runs [21]quotaRun
	n := quotaRuns(p.pairs, &runs)
	for _, r := range runs[:n] {
		if native {
			quotaFill(&work[0], &b[4*r.x], &b[4*r.y], r.rows, r.width, r.step)
			work = work[2*r.width*r.rows+r.step*r.rows*(r.rows-1):]
			continue
		}
		for i := range r.rows {
			y := 4 * (r.y + i)
			for j := range r.width + i*r.step {
				x := 4 * (r.x + j)
				for l := 0; l < 4; l += 2 {
					u := int16(b[x+l]) + int16(b[y+l])
					v := int16(b[x+l+1]) + int16(b[y+l+1])
					work[l/2] = uint32(uint16(u)) | uint32(v)<<16
				}
				work = work[2:]
			}
		}
	}
}

func (p *Quota) scalar(dst []int32, b []int8, work []uint32) {
	for i := 0; i < len(p.words); i += 3 {
		w, u, v := p.words[i], p.words[i+1], p.words[i+2]
		a := [6]uint32{w & 1023, w >> 10 & 2047, w >> 21}
		var s [6]uint32
		if p.pairs == 6 {
			a[3], a[4], a[5] = u&1023, u>>10&2047, u>>21
			s[0], s[1], s[2], s[3] = v&255, v>>8&255, v>>16&255, v>>24
		} else {
			a[3], a[4] = u&2047, v&2047
			s[0], s[1], s[2] = u>>11&127, u>>18&127, u>>25
			s[3], s[4], s[5] = v>>11&127, v>>18&127, v>>25
		}
		var sum [4]int32
		for _, j := range a[:p.pairs] {
			x, y := work[2*j], work[2*j+1]
			sum[0] += int32(int16(x))
			sum[1] += int32(int16(x >> 16))
			sum[2] += int32(int16(y))
			sum[3] += int32(int16(y >> 16))
		}
		for _, j := range s[:16-2*p.pairs] {
			for l := range sum {
				sum[l] += int32(b[4*int(j)+l])
			}
		}
		copy(dst, sum[:])
		dst = dst[4:]
	}
}

// Mul4 overwrites dst and rebuilds the entire right table. Even an
// all -128 row sums to -2048, well inside a signed halfword.
func (p *Quota) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.words) == 0 || len(dst) != 4*(len(p.words)/3) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	p.fill(work, b, native)
	if native {
		quotaRows(&dst[0], &b[0], &p.words[0], &work[0], len(p.words)/3, p.pairs)
	} else {
		p.scalar(dst, b, work)
	}
	return nil
}

// Direct16 reuses Direct8 storage but specializes the loop for d=16.
type Direct16 Direct8

func DirectPositions16(cols []byte, m, k, d int) (*Direct16, error) {
	if d != 16 {
		return nil, ErrShape
	}
	p, err := DirectPositions(cols, m, k, d)
	return (*Direct16)(p), err
}

func (p *Direct16) Bytes() int    { return len(p.columns) }
func (p *Direct16) WorkLen4() int { return 0 }
func (p *Direct16) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || p.m <= 0 || p.degree != 16 || len(dst) != 4*p.m || len(b) != 4*p.k {
		return ErrShape
	}
	if quotaNative(b, nil) {
		unrolled16(&dst[0], &b[0], &p.columns[0], p.m)
		return nil
	}
	return (*Direct8)(p).Mul4(dst, b, work)
}
