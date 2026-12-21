//go:build !purego

package fmatrix

import "sync"

type micro func(*float32, *float32, *float32, int, int, int, int, int)

const kc = 256

type buffer [kc * 24]float32

var pool = sync.Pool{New: func() any { return new(buffer) }}

// The planner keeps the interior regular and optimizes a bounded fringe.
// Index widths in units of four floats. Height choices are exact because
// successive K panels add into the same rows.
const rows = 48
const cols = 24

var height [rows + 1][7]int
var strip [rows + 1][cols + 1]int

func init() {
	var cost [rows + 1][7]int
	for m := 1; m <= rows; m++ {
		for w := 1; w <= 6; w++ {
			best := 1 << 30
			for h := 1; h <= min(m, 8) && table[w][h] != nil; h++ {
				v := cost[m-h][w] + max(16, h*w)*10 + 12
				if v <= best {
					best = v
					height[m][w] = h
				}
			}
			cost[m][w] = best
		}
		var total [cols + 1]int
		for n := 1; n <= cols; n++ {
			best := 1 << 30
			for _, w := range []int{4, 6, 5, 3, 2, 1} {
				if w > n {
					continue
				}
				v := total[n-w] + cost[m][w] + 8
				if v < best {
					best = v
					strip[m][n] = w
				}
			}
			total[n] = best
		}
	}
}
func rowIndex(m int) int {
	if m > rows {
		return rows - 5 + (m-1)%6
	}
	return m
}
func product(c, a, b []float32, m, k, n int, mode policy) {
	if n < 4 {
		Blocked(c, a, b, m, k, n)
		return
	}
	if mode == auto && m >= 96 && k >= 128 && n >= 1024 && n%64 == 0 {
		wide(c, a, b, m, k, n)
		return
	}
	var tmp *buffer
	if mode == packed || mode == auto && m >= 128 && k >= 128 && n >= 1024 {
		tmp = pool.Get().(*buffer)
		defer pool.Put(tmp)
	}
	// Complete every strip before starting the next. For n%4 != 0 the
	// final strip shifts left and re-computes at most three columns.
	for j := 0; j < n; {
		units := min(n/4, (n-j+3)/4)
		w := 4
		if mode == fixed || mode == packed {
			w = min(4, units)
		} else if units > cols && m <= 4 {
			w = 6
		} else if units <= cols {
			w = strip[rowIndex(m)][units]
		}
		width := 4 * w
		j = min(j, n-width)
		for p := 0; p < k; p += kc {
			depth := min(k-p, kc)
			panel, step := b[p*n+j:], n
			if tmp != nil {
				for t := 0; t < depth; t++ {
					copy(tmp[t*width:(t+1)*width], panel[t*n:t*n+width])
				}
				panel, step = tmp[:], width
			}
			add := 0
			if p != 0 {
				add = 1
			}
			for i := 0; i < m; {
				rem := m - i
				h := min(rem, [7]int{0, 8, 8, 7, 6, 5, 4}[w])
				if mode != fixed && mode != packed && rem <= rows {
					h = height[rem][w]
				}
				table[w][h](&c[i*n+j], &a[i*k+p], &panel[0], depth, k*4, step*4, n*4, add)
				i += h
			}
		}
		j += width
	}
}

//go:noescape
func gather(c, t *float32, ids *code, m, n, groups int)

func reduce(c, t []float32, ids []code, m, n, groups int) {
	if n >= 32 {
		gather(&c[0], &t[0], &ids[0], m, n, groups)
	}
	if n < 32 {
		scalarReduce(c, t, ids, m, n, groups, n/32*32)
	}
}

//go:noescape
func gatherPatch(c, t, b *float32, ids *code, offsets *uint32, m, n int)

func patchReduce(c, t, b []float32, ids []code, offsets []uint32, m, n int) {
	if n < 32 {
		scalarPatch(c, t, b, ids, offsets, n)
		return
	}
	gatherPatch(&c[0], &t[0], &b[0], &ids[0], &offsets[0], m, n)
}

//go:noescape
func equalScaled(x, y *float32, n int, factor float32) uint32
func fastMatch(x, y []float32, factor float32) bool {
	return len(x)%16 == 0 && equalScaled(&x[0], &y[0], len(x), factor) == 0
}

const simdCompare = true

// Pack multiple adjacent strips together so cache lines from B are
// consumed in full and the same short A slab feeds all four strips.
const panelDepth = 128

type slab [panelDepth * 64]float32

var slabPool = sync.Pool{New: func() any { return new(slab) }}

func wide(c, a, b []float32, m, k, n int) {
	buf := slabPool.Get().(*slab)
	defer slabPool.Put(buf)
	for p := 0; p < k; p += panelDepth {
		d := min(panelDepth, k-p)
		add := 0
		if p > 0 {
			add = 1
		}
		for j := 0; j < n; j += 64 {
			for t := 0; t < d; t++ {
				x := b[(p+t)*n+j:][:64]
				for q := 0; q < 4; q++ {
					pos := (q*d + t) * 16
					copy(buf[pos:pos+16], x[q*16:q*16+16])
				}
			}
			for i := 0; i < m; {
				h := 6
				if m-i <= rows {
					h = height[m-i][4]
				}
				f := table[4][h]
				for q := 0; q < 4; q++ {
					f(&c[i*n+j+16*q], &a[i*k+p], &buf[q*d*16], d, 4*k, 64, 4*n, add)
				}
				i += h
			}
		}
	}
}

func panelProduct(c, a, b []float32, h, k, width, stride int) {
	if width != 8 {
		panelGo(c, a, b, h, k, width, stride)
		return
	}
	for i := 0; i < h; i += 8 {
		table[2][min(8, h-i)](&c[i*stride], &a[i*k], &b[0], k, k*4, 32, stride*4, 1)
	}
}
