// Arithmetic checks for independent products. No timing or kernel dispatch.
package simulcheck

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Count the first term of a reduction as an assignment. Count each
// subsequent addition or subtraction once, including operations on zero.
type ops struct{ mul, add int }

func (o *ops) sum(a, b int64) int64     { o.add++; return a + b }
func (o *ops) sub(a, b int64) int64     { o.add++; return a - b }
func (o *ops) product(a, b int64) int64 { o.mul++; return a * b }
func (o *ops) put(dst *int64, v int64, first bool) {
	if first {
		*dst = v
		return
	}
	*dst = o.sum(*dst, v)
}

func dense(a, b []int64, m, k, n int) []int64 {
	out := make([]int64, m*n)
	for i := range m {
		for j := range k {
			for h := range n {
				out[i*n+h] += a[i*k+j] * b[j*n+h]
			}
		}
	}
	return out
}

// Pan's two-product identity. A is m by k, B and U are k by n, V
// is n by m. The second output is k by m. The cubic array is never
// stored. Initializing both reductions from their first term avoids
// two extra additions per pair of output entries.
func pair(a, b, u, v []int64, m, k, n int) (x, y []int64, o ops) {
	x, y = make([]int64, m*n), make([]int64, k*m)
	ar, br := make([]int64, m), make([]int64, k)
	uc, vc := make([]int64, n), make([]int64, m)
	qr, qc := make([]int64, k), make([]int64, n)
	for i := range m {
		for j := range k {
			o.put(&ar[i], a[i*k+j], j == 0)
		}
		for h := range n {
			o.put(&vc[i], v[h*m+i], h == 0)
		}
	}
	for j := range k {
		for h := range n {
			idx := j*n + h
			o.put(&br[j], b[idx], h == 0)
			o.put(&uc[h], u[idx], j == 0)
			q := o.product(u[idx], b[idx])
			o.put(&qr[j], q, h == 0)
			o.put(&qc[h], q, j == 0)
		}
	}
	for i := range m {
		for j := range k {
			for h := range n {
				p := o.product(o.sum(a[i*k+j], u[j*n+h]), o.sum(b[j*n+h], v[h*m+i]))
				o.put(&x[i*n+h], p, j == 0)
				o.put(&y[j*m+i], p, h == 0)
			}
		}
		for h := range n {
			c := o.product(o.sum(ar[i], uc[h]), v[h*m+i])
			x[i*n+h] = o.sub(o.sub(x[i*n+h], qc[h]), c)
		}
		for j := range k {
			c := o.product(a[i*k+j], o.sum(br[j], vc[i]))
			y[j*m+i] = o.sub(o.sub(y[j*m+i], qr[j]), c)
		}
	}
	return
}

func checkPair(t *testing.T, a, b, u, v []int64, m, k, n int) ops {
	t.Helper()
	x, y, o := pair(a, b, u, v, m, k, n)
	want := ops{m*k*n + m*k + k*n + m*n, 4*m*k*n + 3*m*k + 3*m*n + 4*k*n - 2*(m+k+n)}
	if o != want || !slices.Equal(x, dense(a, b, m, k, n)) || !slices.Equal(y, dense(u, v, k, n, m)) {
		t.Fatalf("shape %d %d %d, A=%v B=%v U=%v V=%v, got %v %v ops=%v want ops=%v", m, k, n, a, b, u, v, x, y, o, want)
	}
	return o
}

func TestPanAllBinary(t *testing.T) {
	var row [16]int64
	for mask := range 1 << 16 {
		for i := range row {
			row[i] = int64(mask >> i & 1)
		}
		checkPair(t, row[:4], row[4:8], row[8:12], row[12:], 2, 2, 2)
	}
}

func TestPanRectangles(t *testing.T) {
	rng := rand.New(rand.NewPCG(55, 231))
	for m := 1; m <= 8; m++ {
		for k := 1; k <= 8; k++ {
			for n := 1; n <= 8; n++ {
				draw := func(l int) []int64 {
					v := make([]int64, l)
					for i := range v {
						v[i] = int64(rng.IntN(257)) - 128
					}
					return v
				}
				op := checkPair(t, draw(m*k), draw(k*n), draw(k*n), draw(n*m), m, k, n)
				if m == k && k == n && (n == 2 || n == 4 || n == 8) {
					t.Logf("n=%d separate mul/add=%d/%d joint mul/add=%d/%d", n, 2*n*n*n, 2*n*n*(n-1), op.mul, op.add)
				}
			}
		}
	}
}
