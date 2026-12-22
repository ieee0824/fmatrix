package corner

import (
	"math"
	"math/bits"
	"slices"
	"unsafe"
)

// A job is one row of E, or one column of F after exchanging the axes.
// The interval in src is nonempty. The selected query list contains
// all terms needed by this job and less than twice their number.
type job struct {
	lo, hi, band, limit int
	sum                 int64
}

type sweep struct {
	src     []Entry
	jobs    []job
	lists   [][]Entry
	degrees []int // only retained when some lists need a degree test
}

// Plan holds a prepared product. It is safe to share between readers
// with distinct output and work slices.
type Plan struct {
	m, k, n    int
	rows, cols sweep
	counts     Counts
}

// Counts records the work for the inner factor, before restoring the
// two output axes. Counts of visits saturate at MaxUint64 on overflow.
type Counts struct {
	Left, Right int    // number of input differences
	Rows, Cols  uint64 // terms used in the row and column sweeps
	Visits      uint64 // inspected query entries, including skipped ones
	Sources     uint64 // entries in the nonempty source jobs
}

func addCount(x uint64, y int) uint64 {
	if ^x < uint64(y) {
		return math.MaxUint64
	}
	return x + uint64(y)
}

// Dims returns m,k,n for the two matrices in this plan.
func (p *Plan) Dims() (m, k, n int) { return p.m, p.k, p.n }

// Counts returns the actual number of terms and query visits.
func (p *Plan) Counts() Counts { return p.counts }

func (s *sweep) bytes() int64 {
	n := int64(cap(s.src))*16 + int64(cap(s.jobs))*int64(unsafe.Sizeof(job{}))
	n += int64(cap(s.lists)) * int64(unsafe.Sizeof([]Entry{}))
	n += int64(cap(s.degrees)) * int64(unsafe.Sizeof(int(0)))
	for _, l := range s.lists {
		if len(l) > 0 && len(s.src) > 0 && &l[0] == &s.src[0] {
			continue // A*A can reuse the same backing array twice.
		}
		n += int64(cap(l)) * 16
	}
	return n
}

// Bytes counts the capacities of all retained backing arrays once,
// including the input arrays if the plan shares them. Go object
// headers and the output buffer are excluded.
func (p *Plan) Bytes() int64 { return p.rows.bytes() + p.cols.bytes() }

type mode int

const (
	byDegree mode = iota
	byRow
	byCol
)

// Prepare assigns every pair (row of E, column of F) to the cheaper
// orientation. E and F are the mixed differences of A and B.
// The inputs are immutable and may be released after preparation.
func Prepare(a, b *Matrix) (*Plan, error) { return prepare(a, b, byDegree) }

// PrepareRows always sweeps along the rows. This may inspect more
// terms than Prepare but also permits streaming with Visit.
func PrepareRows(a, b *Matrix) (*Plan, error) { return prepare(a, b, byRow) }

// PrepareCols always sweeps along columns. It is a useful control
// when there are many fewer output columns than rows.
func PrepareCols(a, b *Matrix) (*Plan, error) { return prepare(a, b, byCol) }

func compatible(a, b *Matrix) error {
	if a == nil || b == nil || a.m <= 0 || b.n <= 0 || a.n != b.m {
		return ErrShape
	}
	if a.bound != 0 && b.bound > math.MaxInt64/a.bound/int64(a.n) {
		return ErrRange
	}
	return nil
}

func prepare(a, b *Matrix, how mode) (*Plan, error) {
	if err := compatible(a, b); err != nil {
		return nil, err
	}
	m, k, n := a.m, a.n, b.n
	p := &Plan{m: m, k: k, n: n, counts: Counts{Left: len(a.data), Right: len(b.data)}}
	if len(a.data) == 0 || len(b.data) == 0 {
		return p, nil
	}
	da, db := make([]int, m), make([]int, n)
	for _, e := range a.data {
		da[e.Row]++
	}
	for _, e := range b.data {
		db[e.Col]++
	}
	assigned := how == byDegree
	if how != byCol {
		p.rows = buildSweep(k, a.data, b.data, da, db, assigned, 0, &p.counts, &p.counts.Rows)
	}
	if how != byRow && (!assigned || slices.Max(db) > minPositive(da)) {
		p.cols = buildSweep(k, transpose(b.data, n), transpose(a.data, k), db, da, assigned, 1, &p.counts, &p.counts.Cols)
	}
	return p, nil
}

func minPositive(degrees []int) int {
	v := math.MaxInt
	for _, d := range degrees {
		if d > 0 && d < v {
			v = d
		}
	}
	return v
}

// transpose preserves the order within a new row. A huge, mostly
// empty inner dimension must not cause an allocation of that length.
func transpose(entries []Entry, rows int) []Entry {
	r := make([]Entry, len(entries))
	if rows > len(entries) {
		for i, e := range entries {
			r[i] = Entry{e.Col, e.Row, e.Value}
		}
		slices.SortFunc(r, less)
		return r
	}
	offsets := make([]int, rows)
	for _, e := range entries {
		offsets[e.Col]++
	}
	next := 0
	for i, n := range offsets {
		offsets[i], next = next, next+n
	}
	for _, e := range entries {
		r[offsets[e.Col]] = Entry{e.Col, e.Row, e.Value}
		offsets[e.Col]++
	}
	return r
}

// Use a single list for all jobs whose query counts have the same
// bit length. Thus we store fewer than 4*len(dst) query entries in
// total. Equal degrees go to the row sweep, which has strict=0.
func buildSweep(k int, src, dst []Entry, left, right []int, assigned bool, strict int, counts *Counts, used *uint64) sweep {
	maxDegree := slices.Max(right)
	mass := make([]int, maxDegree+1)
	for _, d := range right {
		mass[d] += d
	}
	for d := 1; d <= maxDegree; d++ {
		mass[d] += mass[d-1]
	}
	var cut [bits.UintSize]int
	var s sweep
	lo := 0
	biggest := -1
	for _, degree := range left {
		hi := lo + degree
		if degree != 0 {
			limit := maxDegree
			if assigned {
				limit = min(limit, degree-strict)
			}
			count := mass[limit]
			if count > 0 {
				band := bits.Len(uint(count)) - 1
				cut[band] = max(cut[band], limit)
				biggest = max(biggest, band)
				var h int64
				for _, e := range src[lo:hi] {
					h += int64(k-int(e.Col)) * e.Value
				}
				s.jobs = append(s.jobs, job{lo, hi, band, limit, h})
				*used = addCount(*used, count)
				counts.Sources = addCount(counts.Sources, degree)
			}
		}
		lo = hi
	}
	if biggest < 0 {
		return s
	}
	s.src = src
	s.lists = make([][]Entry, biggest+1)
	for b := biggest; b >= 0; b-- {
		if cut[b] == 0 {
			continue
		}
		size := mass[cut[b]]
		if size < len(dst) {
			next := make([]Entry, 0, size)
			for _, e := range dst {
				if right[e.Col] <= cut[b] {
					next = append(next, e)
				}
			}
			dst = next
		}
		s.lists[b] = dst
	}
	for i := range s.jobs {
		j := &s.jobs[i]
		v := len(s.lists[j.band])
		counts.Visits = addCount(counts.Visits, v)
		if v == mass[j.limit] {
			j.limit = 0 // no filtering in the product
		} else {
			s.degrees = right
		}
	}
	return s
}
