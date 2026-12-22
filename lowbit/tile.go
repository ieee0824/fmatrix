package lowbit

import "math"

// TileLeft stores eight rows at a time in 8-element chunks. With
// four-bit inputs, one chunk holds the high digit from row i and
// the low digit from row i+4. It does not need row sums.
type TileLeft struct {
	m, k, pitch, width int
	data               []int8
	// The 16x control is only constructed by the benchmark build.
	scaled bool
}

// TileRight groups up to eight columns and pads the last group to
// an even number of columns. It retains no row-major input.
type TileRight struct {
	k, n, pitch int
	data        []int8
	sum         []int32
}

// PackTileLeft accepts row-major signed values of width 4 or 8.
// It is designed for several output columns per scan of the left side.
func PackTileLeft(a []int8, m, k, width int) (*TileLeft, error) {
	if width != 4 && width != 8 {
		return nil, ErrWidth
	}
	if err := check(a, m, k, width); err != nil {
		return nil, err
	}
	pitch := (int64(k) + 7) &^ 7
	size := (int64(m) + 7) / 8 * int64(width) * pitch
	if size > math.MaxInt32 {
		return nil, ErrShape
	}
	if width == 4 {
		for _, v := range a {
			if v < -8 || v > 7 {
				return nil, ErrValue
			}
		}
	}
	l := &TileLeft{m: m, k: k, pitch: int(pitch), width: width, data: make([]int8, size)}
	for base := 0; base < m; base += 8 {
		dest := l.data[base/8*l.pitch*width:][:l.pitch*width]
		for t := 0; t < k; t += 8 {
			z := dest[t*width:][:8*width]
			n := min(8, k-t)
			for i := range min(width, m-base) {
				off := (base+i)*k + t
				out := z[i*8 : i*8+n]
				src := a[off : off+n]
				if width == 8 {
					copy(out, src)
					continue
				}
				if base+i+4 < m {
					lower := a[off+4*k : off+4*k+n]
					for j, h := range src {
						out[j] = (h << 4) | (lower[j] + 8)
					}
				} else {
					for j, h := range src {
						out[j] = (h << 4) | 8
					}
				}
			}
		}
	}
	return l, nil
}

// PackTileRight packs a k-by-n signed byte matrix stored in row-major
// order. For each pair of columns, the first eight bytes come from the
// first column. Column sums are for the four-bit offset correction.
func PackTileRight(b []int8, k, n int) (*TileRight, error) {
	if err := check(b, k, n, 8); err != nil {
		return nil, err
	}
	r, err := allocateTileRight(k, n)
	if err != nil {
		return nil, err
	}
	r.fill(b, true)
	return r, nil
}

func allocateTileRight(k, n int) (*TileRight, error) {
	if k <= 0 || n <= 0 || k > math.MaxInt32/n {
		return nil, ErrShape
	}
	pitch := (int64(k) + 7) &^ 7
	even := (int64(n) + 1) &^ 1
	if even*pitch > math.MaxInt32 || even*4 > math.MaxInt32 {
		return nil, ErrShape
	}
	r := &TileRight{k: k, n: n, pitch: int(pitch), data: make([]int8, pitch*even), sum: make([]int32, even)}
	return r, nil
}

// TileWorkspace can be reused across changing k-by-n right matrices
// with one shape. A workspace must not be shared by concurrent calls.
type TileWorkspace struct{ r *TileRight }

func NewTileWorkspace(k, n int) (*TileWorkspace, error) {
	r, err := allocateTileRight(k, n)
	if err != nil {
		return nil, err
	}
	return &TileWorkspace{r}, nil
}

func (w *TileWorkspace) Bytes() int64 { return w.r.Bytes() }

// MulFresh packs one right matrix in the workspace, then multiplies.
// It does not retain the caller's b slice or allocate per product.
func (l *TileLeft) MulFresh(c []int32, b []int8, work *TileWorkspace) error {
	if work == nil || work.r == nil {
		return ErrWorkspace
	}
	r := work.r
	if l == nil || l.k != r.k || len(b) != r.k*r.n {
		return ErrShape
	}
	r.fill(b, l.width == 4 && !l.scaled)
	return l.Mul(c, r)
}

func (r *TileRight) fill(b []int8, needSum bool) {
	for base := 0; base < r.n; base += 8 {
		n := min(8, r.n-base)
		cols := (n + 1) &^ 1
		var sums [8]int32
		data := r.data[base*r.pitch:][:cols*r.pitch]
		first := packNative(data, b[base:], &sums, n, r.n, r.k, needSum)
		for t := first; t < r.k; t += 8 {
			chunk := data[t*cols:][:cols*8]
			for i := range min(8, r.k-t) {
				p := (t+i)*r.n + base
				if needSum {
					for j, v := range b[p : p+n] {
						chunk[j*8+i] = v
						sums[j] += int32(v)
					}
				} else {
					for j, v := range b[p : p+n] {
						chunk[j*8+i] = v
					}
				}
			}
		}
		copy(r.sum[base:], sums[:cols])
	}
}

func (l *TileLeft) Dims() (m, k, width int) { return l.m, l.k, l.width }
func (r *TileRight) Dims() (k, n int)       { return r.k, r.n }

// Bytes returns the packed payload size including all padding.
func (l *TileLeft) Bytes() int64 { return int64(len(l.data)) }

// Bytes includes the column sums, also when multiplying an 8-bit left.
func (r *TileRight) Bytes() int64 { return int64(len(r.data)) + 4*int64(len(r.sum)) }

// Mul fills c in row-major order. Both inputs remain compressed. K is
// checked against the worst-case signed int32 bound before writing c.
func (l *TileLeft) Mul(c []int32, r *TileRight) error {
	if l == nil || r == nil || l.m == 0 || r.n == 0 || l.k != r.k || l.m > math.MaxInt32/r.n || len(c) != l.m*r.n {
		return ErrShape
	}
	if l.k > math.MaxInt32>>uint(l.width+6) || l.scaled && l.k > math.MaxInt32>>14 {
		return ErrRange
	}
	l.mul(c, r, 48<<10)
	return nil
}

// When both dimensions have a tail, scratch holds one output tile.
// Neither the hot path nor a partial tile allocates on the heap.
func (l *TileLeft) mul(c []int32, r *TileRight, panelBytes int) {
	rows := 8 * max(1, panelBytes/(l.width*l.pitch))
	if r.n <= 8 {
		rows = l.m
	}
	var tail [64]int32
	for i := 0; i < l.m; i += rows {
		height := min(l.m-i, rows)
		data := l.data[i/8*l.width*l.pitch:]
		for j := 0; j < r.n; j += 8 {
			width := min(8, r.n-j)
			cols := (width + 1) &^ 1
			x := r.data[j*r.pitch:][:cols*r.pitch]
			sums := r.sum[j : j+cols]
			full := height &^ 7
			if width != cols {
				full = 0
			}
			if full > 0 {
				l.compute(c[i*r.n+j:], data, x, sums, full/8, r.n)
			}
			for start := full; start < height; start += 8 {
				l.compute(tail[:], data[start/8*l.width*l.pitch:], x, sums, 1, cols)
				for a := range min(8, height-start) {
					p := (i+start+a)*r.n + j
					copy(c[p:p+width], tail[a*cols:a*cols+width])
				}
			}
		}
	}
}

func (l *TileLeft) compute(c []int32, a, b []int8, sums []int32, strips, stride int) {
	if l.nativeTile(c, a, b, sums, strips, stride) {
		return
	}
	l.portableTile(c, a, b, sums, strips, stride)
}

func (l *TileLeft) portableTile(c []int32, a, b []int8, sums []int32, strips, stride int) {
	cols := len(sums)
	for s := range strips {
		for i := range l.width {
			for j := range cols {
				var hi, lo int32
				for t := 0; t < l.pitch; t += 8 {
					p := a[s*l.pitch*l.width+t*l.width+i*8:][:8]
					x := b[t*cols+j*8:][:8]
					if l.width == 8 {
						for h, v := range p {
							hi += int32(v) * int32(x[h])
						}
					} else if l.scaled {
						for h, v := range p {
							hi += int32(v&-16) * int32(x[h])
							lo += int32(v<<4) * int32(x[h])
						}
					} else {
						for h, v := range p {
							hi += int32(v>>4) * int32(x[h])
							lo += int32(v) * int32(x[h])
						}
					}
				}
				if l.width == 4 {
					if l.scaled {
						hi >>= 4
						lo >>= 4
					} else {
						lo -= (hi << 4) + (sums[j] << 3)
					}
					c[(8*s+i+4)*stride+j] = lo
				}
				c[(8*s+i)*stride+j] = hi
			}
		}
	}
}
