package fixture

import (
	"bufio"
	"fmt"
	"io"
)

// Gaps holds the nonnegative seconds between consecutive events,
// independently on the two sides of a strict time cut. A gap >=K
// contributes nothing to any of the K threshold counts and is stored
// as K. No vertex labels or absolute timestamps are retained.
type Gaps struct {
	Before, After []int32
	K             int
}

func CollegeGaps(m, k, n, cut int) (Gaps, error) {
	z, err := openCollege()
	if err != nil {
		return Gaps{}, err
	}
	defer z.Close()
	return readGaps(z, m, k, n, cut, 59835)
}

func readGaps(src io.Reader, m, k, n, cut, total int) (Gaps, error) {
	if m < 1 || n < 1 || k < 1 || k > 1<<31-1 || cut <= m || cut >= total-n {
		return Gaps{}, fmt.Errorf("invalid gap dimensions or cut")
	}
	g := Gaps{make([]int32, m), make([]int32, n), k}
	r := bufio.NewReader(src)
	var prev int64
	for i := range total {
		var from, to int
		var stamp int64
		if _, err := fmt.Fscan(r, &from, &to, &stamp); err != nil {
			return Gaps{}, err
		}
		if stamp < prev || i == cut && stamp == prev || from < 1 || to < 1 || from > 1899 || to > 1899 {
			return Gaps{}, fmt.Errorf("invalid temporal edge")
		}
		gap := int32(min(int64(k), stamp-prev))
		if cut-m <= i && i < cut {
			g.Before[cut-1-i] = gap
		}
		if cut < i && i <= cut+n {
			g.After[i-cut-1] = gap
		}
		prev = stamp
	}
	var extra string
	if _, err := fmt.Fscan(r, &extra); err != io.EOF {
		return Gaps{}, fmt.Errorf("unexpected gap data or gzip error")
	}
	return g, nil
}

// Matrices produces ordinary cumulative histograms. The inner
// coordinates are thresholds 0..K-1 seconds.
func (g Gaps) Matrices() ([]int32, []int32) {
	m, k, n := len(g.Before), g.K, len(g.After)
	a, b := make([]int32, m*k), make([]int32, k*n)
	for i, gap := range g.Before {
		row := a[i*k : i*k+k]
		if i > 0 {
			copy(row, a[i*k-k:i*k])
		}
		for t := int(gap); t < k; t++ {
			row[t]++
		}
	}
	for t := range k {
		var count int32
		row := b[t*n : t*n+n]
		for j, gap := range g.After {
			if int(gap) <= t {
				count++
			}
			row[j] = count
		}
	}
	return a, b
}

// Cross directly integrates the product of the two count curves at
// every pair of window lengths. Only the two gap vectors are needed.
func (g Gaps) Cross(c []int64) {
	n := len(g.After)
	if len(c) != len(g.Before)*n {
		panic("invalid output shape")
	}
	for i, x := range g.Before {
		var acc int64
		out := c[i*n : i*n+n]
		for j, y := range g.After {
			acc += int64(g.K) - int64(max(x, y))
			out[j] = acc
			if i != 0 {
				out[j] += c[(i-1)*n+j]
			}
		}
	}
}
