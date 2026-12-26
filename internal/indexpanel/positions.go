//go:build !armprobe || colorprobe

package indexpanel

import (
	"math"
	"slices"
	"unsafe"
)

// Preparation records how a regular binary matrix was converted. Only
// Sample+Added rows ever enter the search. Their numbers are not retained.
type Preparation struct {
	Kind                    string // direct, natural, or reordered
	Sample, Added, Attempts int
	Panels, Steps           int
	Reason                  string
}

func validColumns(cols []byte, m, k, d int) bool {
	if m < 1 || m > math.MaxInt/32 || k < 1 || k > 256 || d < 0 || d > k || d > len(cols)/m || len(cols) != m*d {
		return false
	}
	if d == 0 {
		return true
	}
	for i := 0; i < len(cols); i += d {
		last := -1
		for _, j := range cols[i : i+d] {
			if int(j) <= last || int(j) >= k {
				return false
			}
			last = int(j)
		}
	}
	return true
}

func cloneDirect(cols []byte, m, k, d int) *Direct8 {
	return &Direct8{m: m, k: k, degree: d, columns: slices.Clone(cols)}
}

// DirectPositions checks and owns a copy of strictly increasing column
// numbers within each row. Each of the m rows contains d bytes.
func DirectPositions(cols []byte, m, k, d int) (*Direct8, error) {
	if !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	return cloneDirect(cols, m, k, d), nil
}

func support(row []byte) (v vector) {
	for _, j := range row {
		v.set(int(j))
	}
	return
}

// In a no-padding partition of a row-regular matrix each boundary is a
// prefix with constant row sum. Taking the furthest reachable boundary
// minimizes the number of panels in the original order.
func fixedBins(sample []vector, k int) []atom {
	var bad [257]bool
	var counts [257]int
	for n, x := range sample {
		h := 0
		for j := range k {
			h += int((x[j/64] >> (j % 64)) & 1)
			if n == 0 {
				counts[j+1] = h
			} else if counts[j+1] != h {
				bad[j+1] = true
			}
		}
	}
	var bins []atom
	for i := 0; i < k; {
		end := min(k, i+16)
		for end > i && bad[end] {
			end--
		}
		if end == i {
			return nil
		}
		chunk := atom{columns: make([]byte, end-i), ones: counts[end] - counts[i]}
		for j := range chunk.columns {
			chunk.columns[j] = byte(i + j)
		}
		bins = append(bins, chunk)
		i = end
	}
	return bins
}

// Avoid making a permutation table when the ordinary order is already
// cheap enough. Otherwise try a no-padding arrangement of whole classes.
func chooseBins(sample []vector, k int, e *echelon) ([]atom, bool, Completion) {
	plain := fixedBins(sample, k)
	if plain != nil && 66*len(plain) <= 66*((k+15)/16)+k {
		return plain, false, Completion{Status: "prefix"}
	}
	if k > 16 && e.rank == k-1 {
		return nil, false, Completion{Status: "rank"}
	}
	o := observations{sample: sample, m: len(sample), k: k}
	parts, info := o.complete(e.classes(k), DefaultBudget)
	if parts != nil {
		bins := arrange(parts)
		if plain == nil || 66*len(bins)+k < 66*len(plain) {
			return bins, true, info
		}
	}
	return plain, false, info
}

// Fill the indices and validate the counts at the same time. Because
// their sum is d, any mismatch must overflow at least one panel. Return
// the offending row to the search. The buffer is reusable after failure.
func fill(index, cols []byte, m, d int, bins []atom) int {
	var base [257]uint16
	var panelID, local [256]byte
	for i, bin := range bins {
		base[i+1] = base[i] + uint16(bin.ones)
		for j, x := range bin.columns {
			panelID[x], local[x] = byte(i), byte(j)
		}
	}
	var next [256]uint16
	for i := range m {
		off := i/32*(16*d) + i%16
		upper := i%32 >= 16
		copy(next[:len(bins)], base[:len(bins)])
		for _, c := range cols[i*d : (i+1)*d] {
			j := int(panelID[c])
			pos := next[j]
			if pos >= base[j+1] {
				return i
			}
			next[j]++
			target := off + 16*int(pos)
			if upper {
				index[target] |= local[c] << 4
			} else {
				index[target] = local[c]
			}
		}
	}
	return -1
}

// PackPositions consumes the same compressed input as DirectPositions.
// It does not keep the input or construct a dense left matrix. Space
// refers to the reusable plan and its work, excluding the common B and C.
func PackPositions(cols []byte, m, k, d int) (Product, Preparation, error) {
	return packPositions(cols, m, k, d, false)
}

// PackSpread starts with evenly spaced rows, including both endpoints.
// It uses the same space and the same exact refinement test as PackPositions.
func PackSpread(cols []byte, m, k, d int) (Product, Preparation, error) {
	return packPositions(cols, m, k, d, true)
}

func packPositions(cols []byte, m, k, d int, spread bool) (Product, Preparation, error) {
	var stats Preparation
	if !validColumns(cols, m, k, d) {
		return nil, stats, ErrShape
	}
	stats.Kind = "direct"
	size := int64((m+31)/32) * 16 * int64(d)
	if size+66*int64((k+15)/16) > int64(len(cols)) {
		stats.Reason = "size"
		return cloneDirect(cols, m, k, d), stats, nil
	}
	stats.Sample = min(m, 2*k)
	rows := make([]vector, 0, min(m, 3*k-1))
	var e echelon
	add := func(i int) {
		x := support(cols[i*d : (i+1)*d])
		rows = append(rows, x)
		x.xor(rows[0])
		e.insert(x)
	}
	for i := range stats.Sample {
		at := i
		if spread && stats.Sample > 1 {
			at = int(int64(i) * int64(m-1) / int64(stats.Sample-1))
		}
		add(at)
	}
	var storage []byte
	for {
		bins, reorder, info := chooseBins(rows, k, &e)
		stats.Steps += info.Steps
		stats.Attempts++
		stats.Reason = info.Status
		if info.Status == "invalid" || info.Status == "irregular" {
			return nil, stats, ErrShape
		}
		if len(bins) == 0 {
			break
		}
		price := size + 66*int64(len(bins))
		if reorder {
			price += int64(k)
		}
		if price > int64(len(cols)) {
			stats.Reason = "size"
			break
		}
		if storage == nil {
			storage = make([]byte, int(size))
		}
		if bad := fill(storage, cols, m, d, bins); bad >= 0 {
			// All previously observed points satisfy this real affine
			// equality and this one does not. Dimension grows strictly.
			if stats.Added >= k-1 || len(rows) >= m {
				return nil, stats, ErrShape
			}
			add(bad)
			stats.Added++
			continue
		}
		stats.Panels = len(bins)
		p := &Plan{m: m, k: k, maxOnes: d, index: storage, panels: make([]panel, len(bins))}
		for i, b := range bins {
			p.panels[i] = panel{uint8(len(b.columns)), uint8(b.ones)}
		}
		if !reorder {
			stats.Kind = "natural"
			return p, stats, nil
		}
		order := make([]byte, 0, k)
		for _, b := range bins {
			order = append(order, b.columns...)
		}
		stats.Kind = "reordered"
		return &placed{p, order}, stats, nil
	}
	return cloneDirect(cols, m, k, d), stats, nil
}

// placed gathers B directly into the final sixteen-entry right tables.
// The intermediate k words of reordered.Mul4 are no longer needed.
type placed struct {
	p     *Plan
	order []byte
}

func (x *placed) Bytes() int    { return x.p.Bytes() + len(x.order) }
func (x *placed) WorkLen4() int { return x.p.WorkLen4() }
func (x *placed) Mul4(dst []int32, b []int8, work []uint32) error {
	if x == nil || x.p == nil || len(dst) != 4*x.p.m || len(b) != 4*x.p.k || len(work) < x.WorkLen4() {
		return ErrShape
	}
	p := x.p
	table := unsafe.Slice((*int8)(unsafe.Pointer(&work[0])), 4*p.WorkLen4())
	at := 0
	for n, bin := range p.panels {
		row := table[n*64 : (n+1)*64]
		for j, c := range x.order[at : at+int(bin.width)] {
			i := 4 * int(c)
			copy(row[4*j:4*j+4], b[i:i+4])
		}
		clear(row[4*int(bin.width):])
		at += int(bin.width)
	}
	// k<=256 and each column occurs at most once in a row.
	done := 0
	if p.m >= 32 {
		done = mulBlocks(dst, table, p.index, p.panels, p.m/32, false)
	}
	if done < p.m {
		p.scalar(dst, table, done)
	}
	return nil
}
