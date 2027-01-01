package main

// A right transform K by L stays live until the last panel, where
// L=2N/5. Each left panel and all compact results share the final
// M by N destination. Only valid matrix sizes enter this experiment.
type roomLayout struct{ m, k, n, l int }

func newRoom(m, k, n int) roomLayout {
	if m < 1 || m > 1<<15 || k < 1 || k > 2048 || n < 5 || n > 1<<15 || n%5 != 0 {
		panic("workspace shape")
	}
	return roomLayout{m, k, n, 2 * (n / 5)}
}

func (v roomLayout) fits() bool {
	return v.m*(v.n-v.l) >= v.k*(v.l+1)
}

// Compute the next (bottommost unprocessed) panel. A fixed height
// has to fit at the very end. With a known maximum, choose the largest
// possible panel up to that cap at every step.
func (v roomLayout) next(remaining int, fixed bool, capRows int) int {
	if remaining < 1 || remaining > v.m || !v.fits() || capRows < 1 {
		panic("workspace schedule")
	}
	last := v.m*(v.n-v.l) - v.k*v.l
	if fixed {
		return min(remaining, capRows, last/v.k)
	}
	return min(remaining, capRows, (last+remaining*v.l)/(v.k+v.l))
}

// Allow a shorter final panel when choosing a constant height.
// The last and penultimate panels have the least available space.
func (v roomLayout) uniform() int {
	slack := v.m*(v.n-v.l) - v.k*v.l
	for b := v.m; b > 0; b-- {
		r := (v.m-1)%b + 1
		if r*v.k <= slack && (r == v.m || b*v.k <= slack+r*v.l) {
			return b
		}
	}
	return 0
}

// Read a panel with no alignment requirement on the starting trit.
func readRoomPanel(dst []float32, src []byte, at int) {
	src = src[at/5:]
	if r := at % 5; r != 0 {
		n := copy(dst, tritTable[src[0]][r:])
		src, dst = src[1:], dst[n:]
	}
	readPlain(dst, src)
}

// One int64 dot solves a rejected group of five. The encoding uses
// the full depth to guarantee a centered representation on all inputs.
type roomRepair struct {
	radix, bias int64
	lookup      [256]int64
}

func roomRepairTable(k int) *roomRepair {
	p := &roomRepair{}
	p.init(k)
	return p
}
func (p *roomRepair) init(k int) {
	if k < 1 || k > 3072 {
		panic("repair depth")
	}
	*p = roomRepair{radix: 2*int64(k) + 1}
	for range 5 {
		p.bias = p.bias*p.radix + int64(k)
	}
	for i := range 243 {
		for j := 4; j >= 0; j-- {
			p.lookup[i] = p.lookup[i]*p.radix + int64(tritTable[i][j])
		}
	}
}
func (p *roomRepair) restore(total int64) (out [5]int) {
	total += p.bias
	for j := range out {
		out[j] = int(total%p.radix - p.radix/2)
		total /= p.radix
	}
	return out
}
