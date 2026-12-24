package intproduct

// Intervals is a conventional run list in the original coordinate
// order. Pointers index the concatenated runs of rows or columns.
type Intervals struct {
	off  []int
	data []segment
}

type segment struct{ end, value int32 }

// PackIntervals expects adjacent length-k signals, k in [1,2^31).
// Count first to use exact-sized storage even for long constant runs.
func PackIntervals(x []int32, k int) Intervals {
	q := Intervals{off: make([]int, len(x)/k+1)}
	count := 0
	for i := range len(x) / k {
		row := x[i*k : (i+1)*k]
		count++
		for h, v := range row[1:] {
			if v != row[h] {
				count++
			}
		}
		q.off[i+1] = count
	}
	q.data = make([]segment, count)
	n := 0
	for i := range len(x) / k {
		row := x[i*k : (i+1)*k]
		for h, v := range row[1:] {
			if v != row[h] {
				q.data[n] = segment{int32(h + 1), row[h]}
				n++
			}
		}
		q.data[n] = segment{int32(k), row[k-1]}
		n++
	}
	return q
}

// Counts reports stored records and row pointers (in elements).
func (q Intervals) Counts() (runs, pointers int) { return len(q.data), len(q.off) }

func overlap(x, y []segment) int64 {
	var sum int64
	var pos int32
	i, j := 0, 0
	for i < len(x) {
		a, b := x[i], y[j]
		stop := min(a.end, b.end)
		sum += int64(stop-pos) * int64(a.value) * int64(b.value)
		if a.end == stop {
			i++
		}
		if b.end == stop {
			j++
		}
		pos = stop
	}
	return sum
}

// MergeRows takes the dot product of the unexpanded intervals by
// advancing whichever signal changes first, or both on ties.
func MergeRows(dst []int64, x, y Intervals) {
	n := len(y.off) - 1
	for i := range len(x.off) - 1 {
		row := x.data[x.off[i]:x.off[i+1]]
		for j := range n {
			dst[i*n+j] = overlap(row, y.data[y.off[j]:y.off[j+1]])
		}
	}
}
