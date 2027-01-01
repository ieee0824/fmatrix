//go:build armprobe

package digitwork

// ProbeHeader describes a prepared product in the private QEMU fixtures.
// Keep a fixed little-endian layout with no pointers or machine-sized ints.
type ProbeHeader struct {
	M, K, N, D, Span, Staged, Stops, Groups uint32
	Bias, Flag                              uint64
	Check                                   [32]uint32
}

// ProbeGroup is a tile of W=64 words in the computation's input order.
type ProbeGroup = group

// ProbeData runs on the host. Only these operands go to the guest.
func ProbeData(l *Left, r *Right) (ProbeHeader, []int8, []ProbeGroup) {
	h := ProbeHeader{M: uint32(l.m), K: uint32(l.k), N: uint32(r.n), D: uint32(r.d), Span: uint32(l.span),
		Stops: uint32(len(r.checks)), Groups: uint32(len(r.data)), Bias: r.bias, Flag: r.flag}
	if r.staged {
		h.Staged = 1
	}
	for i, v := range r.checks {
		h.Check[i] = uint32(v)
	}
	return h, l.code, r.data
}

// The OS-free guest has no allocator. The fixed buffers are reused across cases.
var probeScratch struct {
	scratch        Scratch
	sums, aux, odd [64]group
}

// ProbeMul uses the same Mul, table, guard, repair and output kernels as
// the host, given a bounded internally generated fixture.
func ProbeMul(dst []float32, h *ProbeHeader, code []int8, data []ProbeGroup) int {
	m, k, n, d := int(h.M), int(h.K), int(h.N), int(h.D)
	l := Left{m: m, k: k, span: int(h.Span), code: code}
	var stops [32]int
	for i, v := range h.Check {
		stops[i] = int(v)
	}
	r := Right{k: k, n: n, d: d, t: 64 / d, bias: h.Bias, flag: h.Flag, mask: 1<<d - 1,
		data: data, checks: stops[:h.Stops], staged: h.Staged != 0}
	p := &probeScratch
	p.scratch.sum, p.scratch.aux, p.scratch.odd = p.sums[:m], p.aux[:m], p.odd[:m]
	return p.scratch.Mul(dst, &l, &r)
}
