//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

func (p *wePlan) run(dst, work []float32, j int, v weVariant) (st weStats) {
	t := p.choose(v.policy)
	st.blind = t == &p.blind
	m, k, n, w := p.m, p.k, p.n, p.width
	off := m * (n - w)
	if !v.single {
		work = dst[:off:off]
	}
	raw := dst[off : m*n : m*n]
	cap := len(work) / (m + w)
	if cap < 1 || v.single && cap < k {
		panic("weave workspace")
	}
	for at := 0; at < k; {
		d := waveChunk(k-at, cap, true)
		a, b := work[:m*d:m*d], work[m*d:][:d*w:d*w]
		p.panels(t, v.kind, a, b, j, at, d)
		if at == 0 {
			single.SGEMM(raw, a, b, m, d, w, d)
		} else {
			single.SGEMMAdd(raw, a, b, m, d, w, d)
		}
		at += d
		st.calls++
		st.peak = max(st.peak, d)
	}
	for i := range m {
		out := dst[i*n:][:n]
		src := raw[i*w:][:w]
		// Exactly the final row can overlap its own source. The ratio
		// 9/24 ensures the previous row cannot touch any unread data.
		if i+1 == m {
			copy(p.check.scratch, src)
			src = p.check.scratch
		}
		if !splitScaledTop(&p.check, out, src) {
			continue
		}
		for lane, err := range p.check.delta {
			if err != 0 {
				v.kind.retry(&t.rule, p.left, i*k, k, p.right[v.kind][j], p.q, lane, src, out, &st.weRetry)
			}
		}
	}
	return
}
