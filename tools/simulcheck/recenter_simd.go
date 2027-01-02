//go:build goexperiment.simd

package main

import (
	"math"

	"fmatrix/internal/single"
)

// The odd last position has no partner in the second stripe.
func reTail(tags, raw []float32, at int, v prefixRule, last bool) {
	h, q := len(raw)/2, len(tags)
	for i := at; i < q; i++ {
		pair := math.Float32bits(tags[i])
		for half := range 2 {
			col := i + half*q
			if col >= h {
				break
			}
			shift := 16 * half
			tag := uint16(pair >> shift)
			z, ok := twistRead(raw[col], raw[h+col])
			if last {
				s := reFinal(z, tag, ok, v)
				raw[col], raw[h+col] = math.Float32frombits(uint32(s[0])), math.Float32frombits(uint32(s[1]))
			} else {
				next, code := reStep(z, tag, ok, v)
				pair = pair&^(0xffff<<shift) | uint32(code)<<shift
				raw[col], raw[h+col] = float32(next[0])*scaledUnit, float32(next[1])*scaledUnit
			}
		}
		if !last {
			tags[i] = math.Float32frombits(pair)
		}
	}
}

// Before expansion the result contains one of the following layouts:
//
// [two panels | two correction bytes per group | two floats per group]
// [two panels | two raw floats per group | two integer sums per group]
//
// On the final pass both layouts leave the same two integer sums at
// the tail. Expand in ascending row order only after consuming all tags.
func (p *rePlan) run(dst, external []float32, j int, mode reMode) (st reStats) {
	m, k, h, q := p.m, p.k, p.h, p.slots
	dst = dst[: m*5*h : m*5*h]
	capacity := p.capacity(mode)
	if capacity < 1 {
		panic("recenter panel too small")
	}
	state := dst[len(dst)-2*m*h:]
	raw := state
	length := m * q
	if mode == reTight {
		length = reTinyWords(m * h)
	}
	tags := dst[len(dst)-2*m*h-length : len(dst)-2*m*h]
	if mode.reset() {
		raw = dst[len(dst)-4*m*h : len(dst)-2*m*h]
	} else if mode != reTight {
		for i := range tags {
			tags[i] = math.Float32frombits(reInit | reInit<<16)
		}
	}
	work := dst
	if mode.outside() {
		work = external
	}
	size := min(capacity, k) * (m + 2*h)
	work = work[:size:size]
	mixed := mode == reMix
	st.steps = reCount(k)
	for step := range st.steps {
		begin, end := step*k/st.steps, (step+1)*k/st.steps
		for at := begin; at < end; {
			d := waveChunk(end-at, capacity, true)
			a, b := work[:m*d:m*d], work[m*d:][:d*2*h:d*2*h]
			p.panels(a, b, j, at, d, mixed)
			if at == 0 || mode.reset() && at == begin {
				single.SGEMM(raw, a, b, m, d, 2*h, d)
			} else {
				single.SGEMMAdd(raw, a, b, m, d, 2*h, d)
				st.adds++
			}
			at += d
			st.calls++
			st.peak = max(st.peak, d)
		}
		for row := range m {
			support := end - begin
			if mode == reSupport {
				support = waveWeight(p.left, row*k+begin, end-begin)
			}
			rule := reRule(support, step == 0, mode == reSupport, mixed)
			src := raw[row*2*h:][:2*h]
			if mode.reset() {
				v := [1]prefixStep{{rule: rule}}
				prefixUpdate(state[row*2*h:][:2*h], src, v[:], 0, step == 0)
			} else if mode == reTight {
				reTinyAdvance(tags, src, row*h, rule, step == 0, step+1 == st.steps)
			} else if step+1 < st.steps {
				reUpdate(tags[row*q:][:q], src, rule)
			} else {
				reFinish(tags[row*q:][:q], src, rule)
			}
		}
	}
	for row := range m {
		out := dst[row*5*h:][:5*h]
		if prefixExpand(out, state[row*2*h:][:2*h], p.good, mixed) {
			p.fix(out, j, row, &st)
		}
	}
	return
}
