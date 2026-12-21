package fmatrix

// DictionaryWorkspace runs dictionary products with 10 KiB of reusable
// scratch, independent of the matrix shape. Use one workspace per caller.
// It never materializes all dictionary products or a decompressed A.
type DictionaryWorkspace struct {
	panels Workspace
	table  [128 * nr]float32
}

// Mul overwrites c with the product of the encoded A and dense B. It accepts
// all representations returned by Compress, Literal, Scaled and Patch, even
// when a single group exceeds 128 representatives. c must not overlap b.
func (w *DictionaryWorkspace) Mul(c []float32, a *Dictionary, b []float32, n int) {
	if !shape(c, a.m, n) || !shape(b, a.k, n) {
		panic("fmatrix: invalid bounded product")
	}
	if len(a.groups) == 0 {
		w.panels.Mul(c, a.raw, b, a.m, a.k, n)
		return
	}
	clear(c)
	if len(c) == 0 {
		return
	}
	// Global dictionary IDs are increasing in group order. Track partial
	// groups across table boundaries without building an auxiliary index.
	for j := 0; j < n; j += nr {
		width := min(nr, n-j)
		g, start, skip := 0, 0, 0
		for base := 0; base < a.count; base += 128 {
			count := min(128, a.count-base)
			table := w.table[:count*width]
			clear(table)
			first := g
			for row := 0; row < count; {
				block := &a.groups[g]
				total := len(block.rows) / block.width
				take := min(count-row, total-skip)
				for p := 0; p < block.width; p += kr {
					d := min(kr, block.width-p)
					right := w.panels.right[:d*width]
					for z := 0; z < d; z++ {
						copy(right[z*width:(z+1)*width], b[(start+p+z)*n+j:])
					}
					for r := 0; r < take; r += mr {
						h := min(mr, take-r)
						left := w.panels.left[:h*d]
						for i := 0; i < h; i++ {
							copy(left[i*d:(i+1)*d], block.rows[(skip+r+i)*block.width+p:])
						}
						panelProduct(table[(row+r)*width:], left, right, h, d, width, width)
					}
				}
				row += take
				skip += take
				if skip == total {
					start += block.width
					g++
					skip = 0
				}
			}
			last := g
			if skip != 0 {
				last++
			}
			for i := 0; i < a.m; i++ {
				dst := c[i*n+j:][:width]
				var codes []code
				if a.offsets == nil {
					offset := i * len(a.groups)
					codes = a.codes[offset+first : offset+last]
				} else {
					codes = a.codes[a.offsets[i]:a.offsets[i+1]]
				}
				for _, ref := range codes {
					if ref.index&original != 0 {
						continue
					}
					id := int(ref.index) - base
					if id < 0 || id >= count {
						continue
					}
					for q, x := range table[id*width : (id+1)*width] {
						dst[q] += ref.factor * x
					}
				}
			}
		}
	}
	if a.offsets != nil {
		for i := 0; i < a.m; i++ {
			dst := c[i*n : (i+1)*n]
			for _, ref := range a.codes[a.offsets[i]:a.offsets[i+1]] {
				if ref.index&original == 0 {
					continue
				}
				start := int(ref.index&^original) * n
				for q, x := range b[start : start+n] {
					dst[q] += ref.factor * x
				}
			}
		}
	}
}
