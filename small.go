package fmatrix

const (
	mr = 16
	kr = 64
	nr = 8
)

// Workspace is reusable scratch for a single multiplication. Do not
// share one instance between concurrent calls. Its size is 6144 bytes.
type Workspace struct {
	left  [mr * kr]float32
	right [kr * nr]float32
}

// Mul computes a dense product with the same bounded working set as
// Compact.Mul. Each copy of A is reused over all output column panels.
func (w *Workspace) Mul(c, a, b []float32, m, k, n int) {
	check(c, a, b, m, k, n)
	w.multiply(c, a, b, nil, nil, m, k, n)
}
func (w *Workspace) multiply(c, a, b []float32, ac, bc *Compact, m, k, n int) {
	clear(c)
	if len(c) == 0 {
		return
	}
	ap, bp := 0, 0
	for p := 0; p < k; p += kr {
		depth := min(k-p, kr)
		next := bp
		for i := 0; i < m; i += mr {
			h := min(m-i, mr)
			left := w.left[:h*depth]
			if ac == nil {
				for r := 0; r < h; r++ {
					copy(left[r*depth:(r+1)*depth], a[(i+r)*k+p:])
				}
			} else {
				ap = decodePanel(left, ac.data, ap)
			}
			next = bp
			for j := 0; j < n; j += nr {
				width := min(n-j, nr)
				right := w.right[:depth*width]
				if bc == nil {
					for l := 0; l < depth; l++ {
						copy(right[l*width:(l+1)*width], b[(p+l)*n+j:])
					}
				} else {
					next = decodePanel(right, bc.data, next)
				}
				panelProduct(c[i*n+j:], left, right, h, depth, width, n)
			}
		}
		bp = next
	}
}
func panelGo(c, a, b []float32, h, k, width, stride int) {
	for r := 0; r < h; r++ {
		row := c[r*stride:][:width]
		for p, v := range a[r*k : (r+1)*k] {
			for j, u := range b[p*width : (p+1)*width] {
				row[j] += v * u
			}
		}
	}
}
