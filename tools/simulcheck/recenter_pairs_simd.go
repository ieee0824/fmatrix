//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"math"
	"simd"
)

// Between two sections overwrite rejected cells with a persistent
// finite marker. On the last section emit low/high and the repair mask.
func rePairRow(raw, lo, hi []float32, good []int32, next int) bool {
	w := simd.Float32s{}.Len()
	bound := simd.BroadcastFloat32s(float32(rePairLimit(next)))
	bias, mask := simd.BroadcastInt32s(1024), simd.BroadcastInt32s(2048)
	marker := simd.BroadcastInt32s(int32(math.Float32bits(reMarker)))
	all := simd.BroadcastInt32s(-1)
	i := 0
	for ; i+w <= len(raw); i += w {
		v := simd.LoadFloat32s(raw[i:])
		safe := v.Abs().LessEqual(bound)
		z := v.Masked(safe).ConvertToInt32()
		u := z.Add(bias)
		ok := safe.And(u.And(mask).Less(mask))
		if next != 0 {
			v.Masked(ok).ToBits().BitsToInt32().Or(marker.AndNot(ok.ToInt32s())).ToBits().BitsToFloat32().Store(raw[i:])
		} else {
			y := u.ShiftAllRight(12)
			z.Sub(y.ShiftAllLeft(12)).ConvertToFloat32().Store(lo[i:])
			y.ConvertToFloat32().Store(hi[i:])
			ok.ToInt32s().Store(good[i:])
			all = all.And(ok.ToInt32s())
		}
	}
	failed := false
	if next == 0 {
		var flags [16]int32
		all.Store(flags[:])
		for j := range w {
			failed = failed || flags[j] == 0
		}
	}
	for ; i < len(raw); i++ {
		x, y, ok := rePairCheck(raw[i], next)
		if next != 0 {
			if !ok {
				raw[i] = reMarker
			}
		} else {
			lo[i], hi[i] = float32(x), float32(y)
			good[i] = -1
			if !ok {
				failed = true
				good[i] = 0
			}
		}
	}
	return failed
}

func rePairProduct(dst []float32, left, right []byte, m, k, n int, good []int32) (st reStats) {
	h := n / 2
	if n%10 != 0 || n < 10 || k < 1 || k > prefixMax || m < 1 {
		panic("recenter pair shape")
	}
	cap := m * h / (m + h)
	if cap == 0 {
		panic("recenter pair capacity")
	}
	// Plan the minimum number of full-output calls first. Group
	// consecutive calls without exceeding the certified depth.
	panels := (k-1)/min(cap, rePairDepth) + 1
	group := rePairDepth / ((k-1)/panels + 1)
	st.steps = (panels-1)/group + 1
	raw := dst[m*h : m*n]
	work := dst[: m*h : m*h]
	for step := range st.steps {
		start, end := step*group*k/panels, min(panels, (step+1)*group)*k/panels
		for at := start; at < end; {
			d := waveChunk(end-at, cap, true)
			a, b := work[:m*d:m*d], work[m*d:][:d*h:d*h]
			for i := range m {
				readRoomPanel(a[i*d:][:d], left, i*k+at)
			}
			readFiveAt(b, right, at*h)
			if at == 0 {
				single.SGEMM(raw, a, b, m, d, h, d)
			} else {
				single.SGEMMAdd(raw, a, b, m, d, h, d)
				st.adds++
			}
			st.calls++
			st.peak = max(st.peak, d)
			at += d
		}
		next := 0
		if end != k {
			next = min(panels, (step+2)*group)*k/panels - end
		}
		if next > 0 {
			rePairRow(raw, nil, nil, nil, next)
			continue
		}
		for i := range m {
			src := raw[i*h:][:h]
			out := dst[i*n:][:n]
			if !rePairRow(src, out[:h], out[h:], good, 0) {
				continue
			}
			for col, ok := range good[:h] {
				if ok == 0 {
					x, y := rePairRepair(left, i*k, k, right, h, col)
					out[col], out[h+col] = float32(x), float32(y)
					st.repairs++
				}
			}
		}
	}
	return
}
