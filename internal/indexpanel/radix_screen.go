//go:build !armprobe || foldprobe

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

// For each prime p dividing m there are two endpoint partitions. In the
// first, p consecutive entries must agree, in the second, p entries at
// stride m/p. Every legal digit is constant on the groups of at least one
// such partition. Each mixed disjoint pair or triple costs one correction.
func endpointMiss(x []byte, m, k, p int, lower *[128]int) {
	n := m / p
	var near, far [16]uint64
	pending := 0
	var first, second [128]int
	flush := func() {
		for j := 0; j+8 <= k; j += 8 {
			a, b := near[j/8], far[j/8]
			for h := range 8 {
				first[j+h] += int(byte(a))
				second[j+h] += int(byte(b))
				a, b = a>>8, b>>8
			}
			near[j/8], far[j/8] = 0, 0
		}
		pending = 0
	}
	for i := range n {
		for z := 0; z+1 < p; z += 2 {
			a, c := (p*i+z)*k, (i+z*n)*k
			b, d := a+k, c+n*k
			for j := 0; j+8 <= k; j += 8 {
				read := binary.LittleEndian.Uint64
				u, v := read(x[a+j:]), read(x[c+j:])
				one, two := u^read(x[b+j:]), v^read(x[d+j:])
				if z+3 == p {
					// For odd p take a final triple. Its minority has size
					// one exactly when the three bits are not unanimous.
					one |= u ^ read(x[b+k+j:])
					two |= v ^ read(x[d+n*k+j:])
				}
				near[j/8] += one
				far[j/8] += two
			}
			// A binary XOR contributes 0 or 1 to every byte, independently.
			pending++
			if pending == 255 {
				flush()
			}
		}
	}
	if pending != 0 {
		flush()
	}
	for j := range k {
		lower[j] = min(lower[j], first[j], second[j])
	}
}

// The last incomplete packet of columns contributes zero. The screen
// accepts false negatives. A positive result must always imply fallback.
// This function is called only after validating every input byte.
func radixReject(x []int8, m, k, price, limit int) bool {
	base := radixFloor(m)
	if base >= limit {
		return true
	}
	if k < 8 {
		return false
	}
	data := unsafe.Slice((*byte)(unsafe.Pointer(&x[0])), len(x))
	var lower [128]int
	for j := range k {
		lower[j] = m
	}
	for h := m; h > 1; {
		p := smallFactor(h)
		if p == m {
			return true
		} // prime, no proper split
		endpointMiss(data, m, k, p, &lower)
		floor := base
		for _, e := range lower[:k] {
			floor += price * e
		}
		if floor < limit {
			return false
		} // another prime can only lower the bound
		for h%p == 0 {
			h /= p
		}
	}
	return true
}

// PackRadixScreen adds a precheck to PackRadixFold before allocating the graph.
// The input scan, fallback rule and emitted format are unchanged.
func PackRadixScreen(x []int8, m, k int, mode RadixMode) (*RadixPlan, error) {
	return packFold(x, m, k, mode, true)
}
