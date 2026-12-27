//go:build !armprobe || rivalprobe

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

// SearchOrder selects the bounded stage after mixed-radix recognition.
// All orders use the same representation and multiplication routines.
type SearchOrder uint8

const (
	// SearchFence uses the original suffix recurrence on difference links.
	// It is a control for the cost of forming binary masks eight at a time.
	SearchFence SearchOrder = iota
	// SearchForward solves prefixes as long as no reference can use five rows.
	SearchForward
	// SearchCarry reuses an adjacent suffix plan and bounds longer copies.
	SearchCarry
	// SearchBoth enters the suffix recurrence only after prefix search fails.
	SearchBoth
)

// The low bits of eight bytes move to positions 56..63. In the product
// the terms have positions 8*i+56-7*j. Exactly i==j gives the top byte,
// and distinct pairs in 0..7 never coincide. Keep the original bytes
// for validation even when a value wraps in the multiplication.
func shiftOctets(a []int8, m, k int) ([]shiftMask, error) {
	if m < 1 || m > 65535 || k < 1 || k > 128 || len(a) != m*k {
		return nil, ErrShape
	}
	if k < 8 {
		return shiftRows(a, m, k)
	}
	// A byte view changes only signedness, never alignment or length.
	data := unsafe.Slice((*byte)(unsafe.Pointer(&a[0])), len(a))
	rows := make([]shiftMask, m)
	var check uint64
	for i := range rows {
		r := data[i*k : (i+1)*k]
		var x shiftMask
		j := 0
		for ; j+8 <= k; j += 8 {
			z := binary.LittleEndian.Uint64(r[j:])
			check |= z
			x[j>>6] |= (z * 0x0102040810204080 >> 56) << (j & 63)
		}
		if j < k {
			// End at the actual row boundary. Only new bits are added,
			// including for widths just past 64, such as 65 or 67.
			z := binary.LittleEndian.Uint64(r[k-8:])
			check |= z
			x[j>>6] |= (z * 0x0102040810204080 >> (64 - (k - j))) << (j & 63)
		}
		rows[i] = x
	}
	if check&0xfefefefefefefefe != 0 {
		return nil, ErrShape
	}
	return rows, nil
}

// PackRouted tries exact shortcuts to the minimum number of bytes and,
// on ties, additions in the period-one/two translation grammar. With
// probes=-1 its costs agree with PackPriced(a,m,k,2,-1). Nonnegative
// limits affect only the final fallback and never change output values.
// Tests, Parents, Extensions and Hits include unsuccessful bounded
// stages. Inspected counts the fallback's own visits independently.
func PackRouted(a []int8, m, k int, order SearchOrder, probes int) (*TranslatePlan, FenceSearch, error) {
	if order > SearchBoth || probes < -1 {
		return nil, FenceSearch{}, ErrShape
	}
	x, err := shiftOctets(a, m, k)
	if err != nil {
		return nil, FenceSearch{}, err
	}
	if p, info := stepPlan(x, k); p != nil {
		return p, FenceSearch{StepSearch: info, Path: "steps"}, nil
	}
	var p *TranslatePlan
	var info FenceSearch
	switch order {
	case SearchFence:
		p, info = fencePlan(x, k, 24*m)
	case SearchCarry:
		p, info = carryPlan(x, k, 24*m)
	case SearchForward, SearchBoth:
		p, info = forwardPlan(x, k, 3*m)
		if p == nil && order == SearchBoth {
			forward := info
			p, info = carryPlan(x, k, 24*m)
			info.Tests += forward.Tests
			info.Parents += forward.Parents
			info.Extensions += forward.Extensions
			info.Hits += forward.Hits
		}
	}
	if p != nil {
		return p, info, nil
	}
	choice, cost := priceAll(x, 2, probes)
	info.ParentSearch = cost
	info.Path = "suffix"
	return shiftEncode(x, k, choice, cost.Bytes), info, nil
}
