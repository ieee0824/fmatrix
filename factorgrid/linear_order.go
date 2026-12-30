package factorgrid

import "math/bits"

// linearOrder stably orders the unsigned keys, even when bit 63 is set.
// Cache the keys. Byte digits that agree everywhere require no pass.
// The small-array branch has a constant bound on the inner loop.
func linearOrder(n int, key func(int) uint64) []int {
	keys := make([]uint64, n)
	order := make([]int, n)
	var vary uint64
	for i := range n {
		order[i] = i
		keys[i] = key(i)
		vary |= keys[i] ^ keys[0]
	}
	if vary == 0 {
		return order
	}
	if n <= 24 {
		for i := 1; i < n; i++ {
			j := i
			for j > 0 && keys[order[j-1]] > keys[i] {
				order[j] = order[j-1]
				j--
			}
			order[j] = i
		}
		return order
	}
	scratch := make([]int, n)
	for vary != 0 {
		shift := uint(bits.TrailingZeros64(vary) &^ 7)
		vary &^= uint64(255) << shift
		var at [256]int
		for _, k := range order {
			at[byte(keys[k]>>shift)]++
		}
		sum := 0
		for i, c := range at {
			at[i] = sum
			sum += c
		}
		for _, k := range order {
			x := byte(keys[k] >> shift)
			scratch[at[x]] = k
			at[x]++
		}
		order, scratch = scratch, order
	}
	return order
}

// Share equal coefficients using deterministic linear work. The
// original dense list can be released at the end of compilation.
func (p *linearProgram) compact() {
	if len(p.constants) < 2 {
		return
	}
	order := linearOrder(len(p.constants), func(i int) uint64 { return uint64(p.constants[i]) })
	// Sorted indices still refer to the original coefficient array.
	// Once a value is read, its old slot can hold its new index.
	var pool []int64
	for _, i := range order {
		c := p.constants[i]
		if len(pool) == 0 || pool[len(pool)-1] != c {
			pool = append(pool, c)
		}
		p.constants[i] = int64(len(pool) - 1)
	}
	for i, g := range p.code {
		if g.to&linearProduct != 0 {
			p.code[i].b = uint32(p.constants[g.b])
		}
	}
	p.constants = pool
}
