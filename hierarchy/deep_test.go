//go:build exhaustive

package hierarchy

import (
	"fmatrix/internal/sumcases"
	"math"
	"slices"
	"testing"
)

// Independent parity elimination on the actual shuffled entries.
func fullModTwo(a []int64, n int) bool {
	width := (n + 63) / 64
	rows := make([][]uint64, n)
	data := make([]uint64, n*width)
	for i := range n {
		rows[i] = data[i*width:][:width]
		for j, x := range a[i*n:][:n] {
			rows[i][j/64] |= uint64(x&1) << uint(j%64)
		}
	}
	for j := range n {
		col, bit := j/64, uint64(1)<<uint(j%64)
		i := j
		for i < n && rows[i][col]&bit == 0 {
			i++
		}
		if i == n {
			return false
		}
		rows[i], rows[j] = rows[j], rows[i]
		for p := j + 1; p < n; p++ {
			if rows[p][col]&bit == 0 {
				continue
			}
			for h := col; h < width; h++ {
				rows[p][h] ^= rows[j][h]
			}
		}
	}
	return true
}

func distinct(a []int64) bool {
	b := slices.Clone(a)
	slices.Sort(b)
	for j := 1; j < len(b); j++ {
		if b[j] == b[j-1] {
			return false
		}
	}
	return true
}

func TestHiddenDeep(t *testing.T) {
	for _, tc := range []struct {
		d, ops, leaves, transfers              int
		start, next, below, end, lo, hi, bound int64
	}{
		{6, 44784, 864, 1872, 8626276, 6296948, 23368839064, 83634410744, 2663, 844208122512, 160128119149443},
		{8, 175872, 2048, 4352, 26038632, 205414698768, 50409665708, 1896828690236, 7151, 12891737123232, 8102672501969155},
	} {
		b := tc.d * tc.d
		n := b * b
		a := sumcases.HiddenHierarchy(tc.d)
		if len(a) != n*n || a[0] != tc.start || a[1] != tc.next || a[n] != tc.below || a[n*n-1] != tc.end {
			t.Fatal("corners", n, a[0], a[1], a[n], a[n*n-1])
		}
		lo, hi, bound := a[0], a[0], int64(0)
		for i := range n {
			var total int64
			for _, v := range a[i*n:][:n] {
				if v <= 0 || total > math.MaxInt64-v {
					t.Fatal("positive row sum")
				}
				total += v
				lo = min(lo, v)
				hi = max(hi, v)
			}
			bound = max(bound, total)
		}
		if lo != tc.lo || hi != tc.hi || bound != tc.bound || bound > math.MaxInt64/128 {
			t.Fatal("range", lo, hi, bound)
		}
		if !distinct(a) || !fullModTwo(a, n) {
			t.Fatal("distinct or full rank", n)
		}
		p, err := CompileWith(a, n, Options{Search: Minors})
		if err != nil {
			t.Fatal(err)
		}
		s := p.Stats()
		t.Log("n", n, "max row sum", bound, "stats", s, "retained", p.RetainedBytes(), "work", p.WorkLen()*8)
		if s.Levels != 2 || s.Internal != 1+2*b || s.Leaves != tc.leaves || s.Transfers != tc.transfers || s.Multiplies != tc.ops || s.Additions != tc.ops-n {
			t.Fatal(n, s)
		}
		check(t, a, p, 1, false)
		check(t, a, p, 4, false)
		folded := p.ReuseCorrections()
		expected := map[int]int{1296: 44064, 4096: 173824}[n]
		fs := folded.Stats()
		if fs.Multiplies != expected || fs.SavedMultiplies != s.Multiplies-expected || fs.Additions != s.Additions || fs.SharedTransfers != 4*b {
			t.Fatal("shared", n, fs)
		}
		check(t, a, folded, 2, false)
		t.Log("reused", n, fs, folded.RetainedBytes())
	}
}
