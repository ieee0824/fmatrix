//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// The ordinary uncompressed baseline uses the same four right operands
// as all other methods. Only the four actually used copies are retained.
func (r *rowData) reDense(dst []float32) single.Method {
	m, k, n := r.m, r.k, r.n
	a := axisFloat(r.a)
	b := make([]float32, len(r.b)*k*n)
	for j, src := range r.b {
		out := b[j*k*n:][:k*n]
		for i, v := range src {
			out[i] = float32(v)
		}
	}
	r.verify("dense", dst, func(j int) { single.SGEMM(dst, a, b[j*k*n:], m, k, n, k) })
	f := single.BLASSequence(dst, a, b, m, k, n, k, false, benchpair.Changes)
	f(1)
	for i, v := range r.want[len(r.b)-1] {
		if dst[i] != float32(v) {
			panic("recenter sequence")
		}
	}
	return single.Method{Name: "dense", Run: func() { f(1) }, Batch: f}
}

func rePlain(dst, external []float32, left, right []byte, m, k, n int) (st reStats) {
	if n%5 != 0 {
		panic("plain panel")
	}
	for at := 0; at < k; {
		d := waveChunk(k-at, rePart/2, true)
		a, b := external[:m*d:m*d], external[m*d:][:d*n:d*n]
		for i := range m {
			readRoomPanel(a[i*d:][:d], left, i*k+at)
		}
		readPlain(b, right[at*(n/5):])
		if at == 0 {
			single.SGEMM(dst, a, b, m, d, n, d)
		} else {
			single.SGEMMAdd(dst, a, b, m, d, n, d)
			st.adds++
		}
		st.calls++
		st.peak = max(st.peak, d)
		at += d
	}
	st.steps = 1
	return
}

type reSuite struct {
	*rePlan
	dst, work    []float32
	plain, pairs [benchpair.Changes][]byte
	pairGood     []int32
}

func (r *rowData) reSuite() *reSuite {
	if r.n%10 != 0 || r.n/2 > 2047 {
		panic("pair control width")
	}
	p := r.rePlan()
	if p.capacity(reReset) < 1 {
		panic("reset control size")
	}
	g := &reSuite{rePlan: p, dst: make([]float32, r.m*r.n), work: make([]float32, (r.m+r.n)*min(r.k, rePart/2)), pairGood: make([]int32, r.n/2)}
	for j, b := range r.b {
		g.plain[j] = storePlain(b)
		g.pairs[j] = storeColumns(b, r.k, r.n)
	}
	return g
}

func (g *reSuite) plainProduct(j int) reStats {
	return rePlain(g.dst, g.work, g.left, g.plain[j], g.m, g.k, g.n)
}
func (g *reSuite) pairProduct(j int) reStats {
	return rePairProduct(g.dst, g.left, g.pairs[j], g.m, g.k, g.n, g.pairGood)
}

type reVariant struct {
	name string
	mode reMode
}

func reVariants() []reVariant {
	return []reVariant{
		{"reset", reReset}, {"resetout", reResetOut}, {"recenter", reCenter},
		{"support", reSupport}, {"mixed", reMix}, {"outside", reCenterOut}, {"tight", reTight},
	}
}
func init() { recenterMethods = makeRecenter }
func makeRecenter(r *rowData) []single.Method {
	g := r.reSuite()
	methods := []single.Method{
		r.reDense(g.dst),
		r.verify("plain5", g.dst, func(j int) { g.plainProduct(j) }),
		r.verify("pair5", g.dst, func(j int) { g.pairProduct(j) }),
	}
	for _, v := range reVariants() {
		methods = append(methods, r.verify(v.name, g.dst, func(j int) { g.run(g.dst, g.work, j, v.mode) }))
	}
	return methods
}
