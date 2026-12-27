//go:build !armprobe || cartesianprobe

package indexpanel

// CartesianPlan stores a complete product of disjoint one-hot choices
// in the original row order. Shapes are external, as in BinaryLUT.
// A failed recognition keeps a conventional 8-bit table plan instead.
type CartesianPlan struct {
	m, k     int
	mode     CartesianMode
	data     []byte
	fallback *BinaryLUT
}

type CartesianMode byte

const (
	CartesianExpand CartesianMode = 1 + iota
	CartesianExpandGo
	CartesianSplit
	CartesianSplitGo
)

func (p *CartesianPlan) Encoded() bool { return p.fallback == nil }
func (p *CartesianPlan) Bytes() int {
	if !p.Encoded() {
		return 1 + p.fallback.Bytes()
	}
	return len(p.data)
}

// Metadata: mode, constant terms, nonconstant groups, pivot group,
// split at this byte offset in the group list, and a 32-bit stride.
// Each group starts with its radix then its raw column numbers.
// The fastest-changing group comes first.
const cartHeader = 9

func (p *CartesianPlan) span() int {
	x := p.data
	return int(x[5]) | int(x[6])<<8 | int(x[7])<<16 | int(x[8])<<24
}
func (p *CartesianPlan) WorkLen4() int {
	if !p.Encoded() {
		return p.fallback.WorkLen4()
	}
	if p.mode == CartesianExpand || p.mode == CartesianExpandGo {
		return 0
	}
	n := p.span()
	return 2 * (n + p.m/n)
}

// A nonconstant one-hot column contains exactly one run per period.
// The first run gives its stride and the following run its period,
// including the cases of a single period or a final run at the end.
func cartColumn(a []int8, m, k, col int) (stride, radix, choice int, ok bool) {
	first := 0
	for first < m && a[first*k+col] == 0 {
		first++
	}
	if first == m {
		return 0, 0, 0, true
	}
	end := first
	for end < m && a[end*k+col] == 1 {
		end++
	}
	if end == first {
		return
	}
	if end == m && first == 0 {
		return 0, 1, 0, true
	}
	next := end
	for next < m && a[next*k+col] == 0 {
		next++
	}
	step := end - first
	period := m
	if next < m {
		period = next - first
	}
	if step == 0 || first%step != 0 || period%step != 0 || first >= period || m%period != 0 {
		return
	}
	for t := 0; t < m; t += period {
		for j := range period {
			b := a[(t+j)*k+col]
			if uint8(b) > 1 || (b != 0) != (j >= first && j < end) {
				return
			}
		}
	}
	return step, period / step, first / step, true
}

// No attribute descriptions or column order are supplied. Require one
// complete chain of strides. Counts alone cannot detect internal swaps.
func cartRecognize(a []int8, m, k int, mode CartesianMode) []byte {
	var stride, radix, choice [128]int
	var common [128]byte
	fixed, active := 0, 0
	for j := range k {
		s, d, v, ok := cartColumn(a, m, k, j)
		if !ok || d > k {
			return nil
		}
		switch d {
		case 0:
		case 1:
			common[fixed] = byte(j)
			fixed++
		default:
			stride[j], radix[j], choice[j] = s, d, v
			active++
		}
	}
	if m <= 1 || active == 0 {
		return nil
	}
	var groups [256]byte
	factors, offset, pivot, largest, taken := 0, 0, 0, 0, 0
	split, span, cost := 0, 1, m+1
	for step := 1; step < m; {
		var ids [128]byte
		var seen [128]bool
		d, count := 0, 0
		for j := range k {
			if stride[j] != step {
				continue
			}
			if d != 0 && radix[j] != d || seen[choice[j]] {
				return nil
			}
			d = radix[j]
			ids[choice[j]] = byte(j)
			seen[choice[j]] = true
			count++
		}
		if d < 2 || d != count || d > m/step {
			return nil
		}
		groups[offset] = byte(d)
		offset++
		offset += copy(groups[offset:], ids[:d])
		if d > largest {
			pivot, largest = factors, d
		}
		taken += d
		factors++
		step *= d
		if step < m && step+m/step < cost {
			split, span, cost = offset, step, step+m/step
		}
	}
	if taken != active || fixed+factors < 3 {
		return nil
	}
	// A sole varying axis can be split from the constant terms.
	data := make([]byte, cartHeader+fixed+offset)
	data[0], data[1], data[2], data[3], data[4] = byte(mode), byte(fixed), byte(factors), byte(pivot), byte(split)
	for j := range 4 {
		data[j+5] = byte(span >> (8 * j))
	}
	copy(data[cartHeader:], common[:fixed])
	copy(data[cartHeader+fixed:], groups[:offset])
	return data
}

func PackCartesian(a []int8, m, k int, mode CartesianMode) (*CartesianPlan, error) {
	if mode < CartesianExpand || mode > CartesianSplitGo || m <= 0 || k < 1 || k > 128 ||
		m > int(^uint(0)>>1)/32 || m > len(a)/k || len(a) != m*k {
		return nil, ErrShape
	}
	p := &CartesianPlan{m: m, k: k, mode: mode}
	p.data = cartRecognize(a, m, k, mode)
	if p.data == nil {
		q, e := PackBinaryLUT(a, m, k, 8)
		if e != nil {
			return nil, e
		}
		p.fallback = q
	}
	return p, nil
}
