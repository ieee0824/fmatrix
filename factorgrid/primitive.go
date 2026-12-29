package factorgrid

// Scale represents a nonzero integer even for a positive 2^63.
type Scale struct {
	Magnitude uint64
	Negative  bool
}

// Factorization describes the finest unscaled integer product of the
// primitive core. The physical entry (i,j) equals Left[i]*Right[j]
// times the product of the selected entries of Tables (over Z).
// The label digits are defined as for Layout. Block maps the finer
// axes returned by Analyze to the possibly coarser axes here.
type Factorization struct {
	Layout
	Left, Right []Scale
	Tables      [][]uint64
	Block       []int
}

// Factor removes proportional copies and the row and column GCDs.
// It then finds all interactions among the scaled axes by inspecting
// a single row of the resulting primitive core.
func Factor(a []int64, m, n int) (*Factorization, error) {
	v, err := source(a, m, n)
	if err != nil {
		return nil, err
	}
	col, row := v.coordinates(), v.transpose().coordinates()
	l := v.connect(row, col)
	_, d := strip(v, l)
	return primitive(d, l), nil
}

func components(base []uint64, axes []Axis) []int {
	ids, step := make([]int, len(axes)), make([]int, len(axes))
	q := 1
	for i := len(axes) - 1; i >= 0; i-- {
		ids[i], step[i] = i, q
		q *= axes[i].Cols
	}
	for i, x := range axes {
		for j := range i {
			if ids[i] == ids[j] {
				continue
			}
			for t, z := range base {
				dx := t / step[i] % x.Cols * step[i]
				dy := t / step[j] % axes[j].Cols * step[j]
				if dx == 0 || dy == 0 {
					continue
				}
				if (fraction{z, base[t-dx]}).cmp(fraction{base[t-dy], base[t-dx-dy]}) != 0 {
					src, dst := ids[i], ids[j]
					for k, c := range ids {
						if c == src {
							ids[k] = dst
						}
					}
					break
				}
			}
		}
	}
	key := make([]int, len(ids))
	next := 0
	for i, c := range ids {
		if key[c] == 0 {
			next++
			key[c] = next
		}
		ids[i] = key[c] - 1
	}
	return ids
}

// Embed each local digit with all other blocks fixed to zero.
func embed(axes []Axis, blocks []int, ng int, rows bool) [][]int {
	out := make([][]int, ng)
	stride := 1
	for j := len(axes) - 1; j >= 0; j-- {
		b := blocks[j]
		width := axes[j].Cols
		if rows {
			width = axes[j].Rows
		}
		old := out[b]
		if len(old) == 0 {
			old = []int{0}
		}
		pos := make([]int, len(old)*width)
		for t := range width {
			for x, z := range old {
				pos[t*len(old)+x] = z + t*stride
			}
		}
		out[b] = pos
		stride *= width
	}
	return out
}

// regroup preserves relative order inside each block.
func regroup(code []int, axes []Axis, block []int, ng int, rows bool) []int {
	n := len(axes)
	d := coordinates{code: code, radix: make([]int, n)}
	mapping, order := make([]int, n), make([]int, ng)
	for i, g := range axes {
		width := g.Cols
		if rows {
			width = g.Rows
		}
		d.radix[n-i-1] = width
		mapping[n-i-1] = block[i]
	}
	for i := range order {
		order[i] = i
	}
	return d.pack(mapping, order)
}

func primitive(d core, l Layout) *Factorization {
	base := make([]uint64, l.Width)
	for y := range base {
		base[y] = d.at(0, y)
	}
	block := components(base, l.Axes)
	k := 0
	for _, i := range block {
		k = max(k, i+1)
	}
	rows := regroup(l.Row, l.Axes, block, k, true)
	cols := regroup(l.Col, l.Axes, block, k, false)
	f := &Factorization{
		Layout: Layout{l.Height, l.Width, make([]Axis, k), rows, cols},
		Left:   make([]Scale, len(rows)), Right: make([]Scale, len(cols)),
		Tables: make([][]uint64, k), Block: block,
	}
	for i, x := range d.out {
		f.Left[i] = Scale{x, d.src.a[i*d.src.rs] < 0}
	}
	for j, x := range d.in {
		f.Right[j] = Scale{x, d.src.a[j]^d.src.a[0] < 0}
	}
	ii, jj := embed(l.Axes, block, k, true), embed(l.Axes, block, k, false)
	for b := range k {
		r, c := len(ii[b]), len(jj[b])
		f.Axes[b] = Axis{r, c}
		t := make([]uint64, r*c)
		common := uint64(0)
		for x, i := range ii[b] {
			for y, j := range jj[b] {
				z := d.at(i, j)
				common = gcd(common, z)
				t[x*c+y] = z
			}
		}
		for j := range t {
			t[j] /= common
		}
		f.Tables[b] = t
	}
	return f
}
