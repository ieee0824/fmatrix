package fixture

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
)

// Windows contains the endpoint of an earlier edge and the starting
// vertex of a later edge. Indices run outwards from the chosen time cut.
// Only the anonymous integers necessary for the experiment are retained.
type Windows struct {
	Earlier, Later []int
	K              int
}

func College(m, k, n, cut int) (Windows, error) {
	if k != 1899 || m < 1 || n < 1 || m > cut || cut > 59835-n {
		return Windows{}, fmt.Errorf("invalid CollegeMsg windows")
	}
	z, err := openCollege()
	if err != nil {
		return Windows{}, err
	}
	defer z.Close()
	return parseWindows(z, m, k, n, cut, 59835)
}

func openCollege() (*gzip.Reader, error) {
	raw, err := os.ReadFile("build/CollegeMsg.txt.gz")
	if err != nil {
		return nil, fmt.Errorf("run sh tools/college.sh: %w", err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != "50ae2d98ed3bad9ddb18dbd495a89e5e10cfb8f7e86932827db29fc41b41f9fa" {
		return nil, fmt.Errorf("unexpected CollegeMsg checksum")
	}
	return gzip.NewReader(bytes.NewReader(raw))
}

func parseWindows(src io.Reader, m, k, n, cut, total int) (Windows, error) {
	r := bufio.NewReader(src)
	w := Windows{make([]int, m), make([]int, n), k}
	var prev int64
	for i := range total {
		var u, v int
		var stamp int64
		if _, err := fmt.Fscan(r, &u, &v, &stamp); err != nil {
			return Windows{}, err
		}
		if u < 1 || u > k || v < 1 || v > k || stamp < prev || i == cut && stamp == prev {
			return Windows{}, fmt.Errorf("invalid endpoints or non-strict time cut")
		}
		if i >= cut-m && i < cut {
			w.Earlier[cut-1-i] = v - 1
		}
		if i >= cut && i < cut+n {
			w.Later[i-cut] = u - 1
		}
		prev = stamp
	}
	var extra string
	if _, err := fmt.Fscan(r, &extra); err != io.EOF {
		return Windows{}, fmt.Errorf("extra data or gzip error")
	}
	return w, nil
}

// Matrices builds the dense cumulative degree matrices for comparison.
// Row i counts arrivals in the preceding i+1 events, and column j counts
// departures in the following j+1 events.
func (w Windows) Matrices() ([]float32, []float32) {
	m, k, n := len(w.Earlier), w.K, len(w.Later)
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i, x := range w.Earlier {
		row := a[i*k : (i+1)*k]
		if i > 0 {
			copy(row, a[(i-1)*k:i*k])
		}
		row[x]++
	}
	for j, x := range w.Later {
		b[x*n+j] = 1
	}
	for h := range k {
		row := b[h*n : (h+1)*n]
		for j := 1; j < n; j++ {
			row[j] += row[j-1]
		}
	}
	return a, b
}

// Count is an input-aware O(m*n) reference with no matrix product.
// Every match crosses the time cut and corresponds to a two-edge walk.
// A walk may return to the starting vertex. Each pair of events counts.
func (w Windows) Count(dst []float32) {
	n := len(w.Later)
	if len(dst) != len(w.Earlier)*n {
		panic("invalid output")
	}
	for i, x := range w.Earlier {
		var sum int
		row := dst[i*n : (i+1)*n]
		for j, y := range w.Later {
			if x == y {
				sum++
			}
			v := float32(sum)
			if i > 0 {
				v += dst[(i-1)*n+j]
			}
			row[j] = v
		}
	}
}
