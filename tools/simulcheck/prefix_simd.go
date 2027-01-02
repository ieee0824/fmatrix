//go:build goexperiment.simd

package main

import (
	"math"
	"simd"

	"fmatrix/internal/single"
)

// State occupies the tail of the final output. Use bitcasts for storage,
// never floating point arithmetic on its bit patterns (including NaNs).
func prefixUpdate(state, src []float32, steps []prefixStep, stride int, first bool) {
	h, w := len(state)/2, simd.Int32s{}.Len()
	inv, limit := simd.BroadcastFloat32s(scaledBack), simd.BroadcastFloat32s(1<<24-1)
	mask, flag := simd.BroadcastInt32s(2047), simd.BroadcastInt32s(prefixBad)
	offset, k := simd.BroadcastInt32s(prefixOffset), simd.BroadcastInt32s(992)
	i := 0
	for ; i+w <= h; i += w {
		p, r := offset, simd.Int32s{}
		if !first {
			p = simd.LoadFloat32s(state[i:]).ToBits().BitsToInt32()
			r = simd.LoadFloat32s(state[h+i:]).ToBits().BitsToInt32()
		}
		for j, d := range steps {
			b := simd.BroadcastInt32s(d.rule.half)
			f := simd.LoadFloat32s(src[j*stride+i:]).Mul(inv)
			g := simd.LoadFloat32s(src[j*stride+h+i:]).Mul(inv)
			finite := f.Abs().LessEqual(limit).And(g.Abs().LessEqual(limit))
			p = p.Add(f.Masked(finite).ConvertToInt32())
			r = r.Add(g.Masked(finite).ConvertToInt32())
			x, y := p.Add(b), r.Add(b)
			var t simd.Int32s
			if d.rule.shortcut {
				t = p.Sub(p.Sub(r).ShiftAllLeft(5)).ShiftAllRight(11)
			} else {
				u, v := x.ShiftAllRight(11), y.ShiftAllRight(11)
				if d.rule.mixed {
					t = u.Sub(u.Sub(v).ShiftAllLeft(5))
				} else {
					t = u.Add(k.Mul(v))
				}
			}
			high := x.And(mask).Max(y.And(mask)).Max(t.Add(b).And(mask))
			ok := finite.And(high.Less(b.Add(b)))
			p = p.Or(flag.AndNot(ok.ToInt32s()))
		}
		p.ToBits().BitsToFloat32().Store(state[i:])
		r.ToBits().BitsToFloat32().Store(state[h+i:])
	}
	for ; i < h; i++ {
		s := prefixState{prefixOffset, 0}
		if !first {
			s = prefixState{int32(math.Float32bits(state[i])), int32(math.Float32bits(state[h+i]))}
		}
		for j, d := range steps {
			z, ok := twistRead(src[j*stride+i], src[j*stride+h+i])
			s = s.update(z, ok, d.rule)
		}
		state[i], state[h+i] = math.Float32frombits(uint32(s[0])), math.Float32frombits(uint32(s[1]))
	}
}

// At the last row state aliases exactly the last two planes of dst.
// Consume both values of each lane before writing any of its five answers.
func prefixExpand(dst, state []float32, good []int32, mixed bool) bool {
	h, w := len(good), simd.Int32s{}.Len()
	mid, offset := simd.BroadcastInt32s(1024), simd.BroadcastInt32s(prefixOffset)
	k := simd.BroadcastInt32s(992)
	all := simd.BroadcastInt32s(-1)
	var zero simd.Int32s
	i := 0
	for ; i+w <= h; i += w {
		p := simd.LoadFloat32s(state[i:]).ToBits().BitsToInt32()
		r := simd.LoadFloat32s(state[h+i:]).ToBits().BitsToInt32()
		ok := p.GreaterEqual(zero).ToInt32s()
		ok.Store(good[i:])
		all = all.And(ok)
		p = p.Sub(offset)
		u, v := p.Add(mid).ShiftAllRight(11), r.Add(mid).ShiftAllRight(11)
		x, a := p.Sub(u.ShiftAllLeft(11)), r.Sub(v.ShiftAllLeft(11))
		var t, y, last simd.Int32s
		if mixed {
			t = u.Sub(u.Sub(v).ShiftAllLeft(5))
		} else {
			t = u.Add(k.Mul(v))
		}
		high := t.Add(mid).ShiftAllRight(11)
		low := t.Sub(high.ShiftAllLeft(11))
		if mixed {
			y = u.Sub(v).Add(high).Add(high.ShiftAllLeft(6))
			last = zero.Sub(high)
		} else {
			d := high.ShiftAllLeft(1).Sub(v)
			last = d.ShiftAllLeft(4).Add(high)
			y = last.Sub(d)
		}
		x.ConvertToFloat32().Store(dst[i:])
		a.ConvertToFloat32().Store(dst[h+i:])
		low.ConvertToFloat32().Store(dst[2*h+i:])
		y.ConvertToFloat32().Store(dst[3*h+i:])
		last.ConvertToFloat32().Store(dst[4*h+i:])
	}
	var lanes [16]int32
	all.Store(lanes[:])
	alert := false
	for j := range w {
		alert = alert || lanes[j] == 0
	}
	for ; i < h; i++ {
		s := prefixState{int32(math.Float32bits(state[i])), int32(math.Float32bits(state[h+i]))}
		x, ok := s.decode(mixed)
		good[i] = -1
		if !ok {
			alert = true
			good[i] = 0
		}
		for j, y := range x {
			dst[j*h+i] = float32(y)
		}
	}
	return alert
}

func (p *prefixPlan) run(w *rowWork, j int) int {
	h, m, k := p.h, p.m, p.k
	size := 2 * h * m
	state := w.dst[3*h*m:][:size]
	tmp := w.dst[:size:size]
	for i, d := range p.steps {
		if p.stack != nil {
			tmp = p.stack[i*size:][:size:size]
		}
		single.SGEMM(tmp, w.expanded[d.begin:], p.packed[j][d.begin*2*h:], m, d.end-d.begin, 2*h, k)
		if p.stack == nil {
			for row := range m {
				at := row * 2 * h
				prefixUpdate(state[at:][:2*h], tmp[at:][:2*h], p.steps[i:i+1], size, i == 0)
			}
		}
	}
	repairs := 0
	for row := range m {
		at := row * 2 * h
		in := state[at:][:2*h]
		if p.stack != nil {
			prefixUpdate(in, p.stack[at:], p.steps, size, true)
		}
		out := w.dst[row*5*h:][:5*h]
		if prefixExpand(out, in, p.good, p.mixed) {
			for col, flag := range p.good {
				if flag != 0 {
					continue
				}
				repairs++
				x := prefixRepair(p.fix, w.expanded[row*k:][:k], p.code[j], h, col)
				for d, y := range x {
					out[d*h+col] = float32(y)
				}
			}
		}
	}
	return repairs
}
