//go:build exhaustive

package productgrid

import (
	"slices"
	"testing"
)

// This oracle assumes just one factor. It enumerates every perfect
// pairing, divides out each legal diagonal weight and tests rank one
// by integer minors. A positive integral rank-one matrix always splits
// into integral scales by using a primitive row.
func oneFactor(a []int64, n int) bool {
	var perm [4]int
	var search func(int, int) bool
	search = func(i, mask int) bool {
		if i < n {
			for j := range n {
				if mask>>j&1 != 0 {
					continue
				}
				perm[i] = j
				if search(i+1, mask|1<<j) {
					return true
				}
			}
			return false
		}
		var b [16]int64
		copy(b[:], a)
	finish:
		for w := int64(2); w <= a[perm[0]]; w++ {
			for k, j := range perm[:n] {
				q := k*n + j
				if a[q]%w != 0 {
					continue finish
				}
				b[q] = a[q] / w
			}
			for i := 1; i < n; i++ {
				for j := 1; j < n; j++ {
					if b[i*n+j]*b[0] != b[i*n]*b[j] {
						continue finish
					}
				}
			}
			return true
		}
		return false
	}
	return search(0, 0)
}

func TestAllSmallInputs(t *testing.T) {
	// For n=4 there could be two factors, but the diagonal of their
	// product would be at least 4. These inputs have entries at most 2.
	for _, z := range [][2]int{{2, 16}, {3, 3}, {4, 2}} {
		n, base := z[0], z[1]
		count := 1
		for range n * n {
			count *= base
		}
		a := make([]int64, n*n)
		wins := 0
		for i := range count {
			q := i
			for j := range a {
				a[j] = int64(1 + q%base)
				q /= base
			}
			_, e := Compile(a, n)
			if _, f := CompilePeaks(a, n); e != f {
				t.Fatal(a, e, f)
			}
			if (e == nil) != oneFactor(a, n) {
				t.Fatal(a, e)
			}
			if e == nil {
				wins++
			}
		}
		t.Logf("n=%d alphabet=%d tested=%d accepted=%d", n, base, count, wins)
	}
}

func TestAllDistinctScaled(t *testing.T) {
	const n = 1024
	// Distinct prime pairs, all greater than 2. A power of two from
	// the kernel cannot mask which row and column supplied the primes.
	var primes []int64
	for v := int64(3); len(primes) < 2*n; v += 2 {
		ok := true
		for _, d := range primes {
			if d*d > v {
				break
			}
			if v%d == 0 {
				ok = false
				break
			}
		}
		if ok {
			primes = append(primes, v)
		}
	}
	axes := []Axis{{2, 1}, {4, 1}, {2, 3}, {8, 1}, {2, 1}, {4, 3}}
	a := make([]int64, n*n)
	for i := range n {
		for j := range n {
			x, y := (317*i+133)%n, (765*j+712)%n
			v := primes[i] * primes[n+j]
			for _, f := range axes {
				if x%f.Width == y%f.Width {
					v *= 1 + f.Delta
				}
				x /= f.Width
				y /= f.Width
			}
			a[i*n+j] = v
		}
	}
	c := slices.Clone(a)
	slices.Sort(c)
	if len(slices.Compact(c)) != n*n {
		t.Fatal("collision")
	}
	p, err := Compile(a, n)
	if err != nil {
		t.Fatal(err)
	}
	checkProducts(t, a, n, p)
	t.Logf("axes=%v stats=%+v bytes=%d scratch=%d max=%d", p.Axes(), p.Stats(), p.RetainedBytes(), 8*p.WorkLen(), c[len(c)-1])
}
