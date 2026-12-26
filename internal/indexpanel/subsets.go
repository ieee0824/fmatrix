//go:build !armprobe

package indexpanel

import (
	"math"
	"math/bits"
	"slices"
)

// SubsetTables maps a binary row of fixed degree to three indices.
// Only listed subsets are materialized. Parts may overlap: an encoder
// must certify the sum of their indicators at each row, ignoring the pivot.
// The right-side work area also pays for the temporary half tables.
type SubsetTables struct {
	m, k, degree, width int
	pivot               byte
	parts               [3]subsetPart
	data                []byte
	// Rows outside a structural template get their exact answer last.
	rows []uint32
	raw  []byte
}

type subsetPart struct {
	cols []byte
	// A local mask is split at len(cols)/2. Both ranks fit in bytes.
	recipes []uint16
}

func (p *SubsetTables) Width() int    { return p.width }
func (p *SubsetTables) Rewrites() int { return len(p.rows) }
func (p *SubsetTables) Entries() [3]int {
	return [3]int{len(p.parts[0].recipes), len(p.parts[1].recipes), len(p.parts[2].recipes)}
}

func (p *SubsetTables) Bytes() int {
	n := 1 + len(p.data) + 4*len(p.rows) + len(p.raw)
	for _, part := range p.parts {
		n += len(part.cols) + 2*len(part.recipes)
	}
	return n
}

func (p *SubsetTables) WorkLen4() int {
	slots, temp := 0, 0
	for _, part := range p.parts {
		slots += len(part.recipes)
		n := len(part.cols)
		temp = max(temp, 1<<(n/2)+1<<((n+1)/2))
	}
	return 2 * (slots + temp)
}

func halfRecipe(mask, width int) uint16 {
	n := width / 2
	return uint16(mask&(1<<n-1) | (mask>>n)<<8)
}

// PackObservedSubsets does not infer any model for the rows. Discard
// the last of 7..43 live coordinates using the degree, split the rest
// evenly, and retain each observed local mask once per part. Reorder
// the three fields by cardinality before assigning the bit widths.
func PackObservedSubsets(cols []byte, m, k, d int) (*SubsetTables, error) {
	live, _, err := activeMap(cols, m, k, d, 43)
	if err != nil || len(live) < 7 || uint64(m) > math.MaxUint32 || projectionBytes(m, 42) < 0 {
		return nil, ErrShape
	}
	n := len(live) - 1
	p := &SubsetTables{m: m, k: k, degree: d, pivot: live[n]}
	at := 0
	for j := range 3 {
		size := (n + j) / 3
		p.parts[j].cols = live[at : at+size]
		at += size
	}
	p.observe(cols)
	return p, nil
}

// The parts here must form a disjoint partition of the non-pivot
// columns. Grouping by the inferred structure uses this same encoder.
func (p *SubsetTables) observe(cols []byte) {
	m, d := p.m, p.degree
	var masks [256]uint64
	var inverse [3][]uint16
	at := 0
	for j, part := range p.parts {
		for _, x := range part.cols {
			masks[x] = 1 << at
			at++
		}
		inverse[j] = make([]uint16, 1<<len(part.cols))
	}
	ids := make([][3]uint16, m)
	for i := range m {
		var x uint64
		for _, col := range cols[i*d : i*d+d] {
			x |= masks[col]
		}
		for j, table := range inverse {
			part := &p.parts[j]
			key := int(x) & (len(table) - 1)
			if table[key] == 0 {
				part.recipes = append(part.recipes, halfRecipe(key, len(part.cols)))
				table[key] = uint16(len(part.recipes))
			}
			ids[i][j] = table[key] - 1
			x >>= len(part.cols)
		}
	}
	p.encode(ids)
}

func (p *SubsetTables) encode(ids [][3]uint16) {
	order := [3]int{0, 1, 2}
	slices.SortStableFunc(order[:], func(a, b int) int { return len(p.parts[a].recipes) - len(p.parts[b].recipes) })
	saved := p.parts
	p.width = 3
	for i, j := range order {
		p.parts[i] = saved[j]
		p.width = max(p.width, 3*bits.Len(uint(len(saved[j].recipes)-1))-i)
	}
	p.data = make([]byte, projectionBytes(p.m, p.width))
	for i, v := range ids {
		p.set(i, [3]uint16{v[order[0]], v[order[1]], v[order[2]]})
	}
}

// Fields from low to high have widths floor((q+j)/3). Codes are
// emitted in ascending row order so only the first byte may be shared.
func (p *SubsetTables) set(i int, v [3]uint16) {
	a, b := p.width/3, (p.width+1)/3
	code := uint64(v[0]) | uint64(v[1])<<a | uint64(v[2])<<(a+b)
	off := i * p.width
	z := code << (off & 7)
	pos := off >> 3
	p.data[pos] |= byte(z)
	for j := pos + 1; j < (off+p.width+7)>>3; j++ {
		z >>= 8
		p.data[j] = byte(z)
	}
}

func (p *SubsetTables) prepare(w []uint32, b []int8) (starts [3]int) {
	total := 0
	for i, part := range p.parts {
		starts[i] = total
		total += len(part.recipes)
	}
	tmp := w[2*total:]
	for j, part := range p.parts {
		p.preparePiece(w[2*starts[j]:], tmp, b, part, j)
	}
	return starts
}

func (p *SubsetTables) halves(tmp []uint32, b []int8, part subsetPart, j int) int {
	pivot := 4 * int(p.pivot)
	n := len(part.cols)
	half := n / 2
	split := 1 << half
	bias := 0
	if j == 0 {
		bias = p.degree
	}
	if p.degree == 16 && quotaNative(b, tmp) && half >= 3 {
		pivotBlock(&tmp[0], &b[0], &part.cols[0], half, &b[pivot], bias)
		pivotBlock(&tmp[2*split], &b[0], &part.cols[half], n-half, &b[pivot], 0)
	} else {
		pivotBlockGo(tmp, b, part.cols[:half], 0, pivot, bias)
		pivotBlockGo(tmp, b, part.cols[half:], split, pivot, 0)
	}
	return split
}

func (p *SubsetTables) preparePiece(out, tmp []uint32, b []int8, part subsetPart, j int) {
	split := p.halves(tmp, b, part, j)
	if subsetFillNative(out, tmp, tmp[2*split:], part.recipes) {
		return
	}
	for i, r := range part.recipes {
		a, c := roundEntry(tmp, int(byte(r))), roundEntry(tmp, split+int(r>>8))
		putRoundEntry(out, i, roundAdd(a, c, false))
	}
}

func (p *SubsetTables) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	return p.scan(dst, b, w, p.prepare(w, b))
}

func (p *SubsetTables) scan(dst []int32, b []int8, w []uint32, starts [3]int) error {
	done := subsetRowsNative(dst, p.data, w, starts, p.m, p.width)
	for i := done; i < p.m; i++ {
		var word uint64
		off := p.width * i
		for j := (off + p.width - 1) >> 3; j >= off>>3; j-- {
			word = word<<8 | uint64(p.data[j])
		}
		word >>= off & 7
		var sum uint64
		for j, base := range starts {
			width := (p.width + j) / 3
			at := base + (int(word) & (1<<width - 1))
			sum = roundAdd(sum, roundEntry(w, at), false)
			word >>= width
		}
		projectStore(dst[4*i:], sum)
	}
	if len(p.rows) > 0 {
		patch := Repaired{degree: p.degree, raw: p.raw, rows: p.rows}
		if !patch.correctNative(dst, b) {
			for i, at := range p.rows {
				var value [4]int32
				for _, col := range p.raw[p.degree*i : p.degree*(i+1)] {
					for j := range 4 {
						value[j] += int32(b[4*int(col)+j])
					}
				}
				*(*[4]int32)(dst[4*int(at):]) = value
			}
		}
	}
	return nil
}
