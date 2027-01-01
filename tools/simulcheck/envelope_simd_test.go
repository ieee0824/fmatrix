//go:build goexperiment.simd

package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"simd"
	"testing"

	"fmatrix/internal/single"
)

func traceWidth() int { return simd.Float32s{}.Len() }

// Independently determine which blocks should leave the single guard.
// In the exact model an alarm is equivalent to a true digit outside
// the envelope, even when several adjacent digits could have carried.
func checkEnvelope(t *testing.T, r *rowData, w *rowWork, p *envelopePlan, j int, mode envelopeMode) envelopeStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	s := p.run(r, w, j, mode)
	if s.fallback != (len(p.groups) == 0) {
		t.Fatal("fallback")
	}
	for i, v := range r.want[j] {
		if float32(v) != w.dst[i] {
			t.Fatal(r.m, r.k, r.n, mode, j, i, v, w.dst[i], s)
		}
	}
	if s.fallback {
		return s
	}
	sections, visited, alarms := 0, 0, 0
	for _, g := range p.groups {
		width := g.width(mode, r.n)
		if mode == envelopeMarks {
			step := traceWidth()
			width *= step
			for left := 0; left < r.n; left += width {
				right := min(left+width, r.n)
				for lane := left; lane < min(right, left+step); lane++ {
					sections++
					bad := false
					for _, row := range g.row {
						for col := lane; col < right; col += step {
							if oddAbs(int(r.want[j][row*r.n+col])) > g.full {
								bad = true
								break
							}
						}
					}
					if bad {
						alarms++
						visited += 1 + (right-1-lane)/step
					}
				}
			}
			continue
		}
		for left := 0; left < r.n; left += width {
			sections++
			right := min(left+width, r.n)
			hit := false
			for _, row := range g.row {
				for _, v := range r.want[j][row*r.n+left : row*r.n+right] {
					if oddAbs(int(v)) > g.full {
						hit = true
						break
					}
				}
			}
			if hit {
				alarms++
				visited += right - left
			}
		}
	}
	if s.blocks != sections || mode != envelopeSeparate && (s.rescans != alarms || s.entries != visited) {
		t.Fatal(r.k, mode, sections, alarms, visited, s)
	}
	if s.direct < 3*s.high || s.direct > 3*(s.high+s.wide) || s.entries < s.rescans || s.direct > 3*s.entries || s.parity > 2*s.possible || s.changed > s.parity {
		t.Fatal(s)
	}
	return s
}

func TestEnvelopeProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	rng := rand.New(rand.NewPCG(531, 98131))
	var fallback, ok, high, changed int
	for trial := range 75 {
		k := []int{1, 127, 256, 288, 352, 384, 416, 447, 512, 2047}[trial%10]
		n, m := 1+rng.IntN(577), 3*(1+rng.IntN(6))
		if trial%11 == 0 {
			m++
		}
		if trial == 2 || trial == 5 {
			n = 16*traceWidth()*32 + 11
		}
		r := drawRows(rectCase{"envelope", m, k, n, uint64(9523 + trial)})
		if trial%10 == 2 {
			for i := range r.a {
				r.a[i] = 1
			}
			for j, b := range r.b {
				for i := range b {
					b[i] = int8(1 - 2*((i%n)%2))
				}
				if j < 2 {
					for i := 0; i < k; i++ {
						if i >= 88 {
							clear(b[i*n : (i+1)*n])
						}
					}
				}
			}
			// Cancel only selected high observations.
			for i := 2 * (m / 3) * k; i < m*k; i++ {
				if i/k%2 == 1 {
					r.a[i] = 1 - 2*int8(i%2)
				}
			}
			r.reference()
		}
		w := r.tripleWork()
		p := r.marginGroups(r.supports(), false).overwrite(k, n)
		for j := range r.b {
			for mode := envelopeSeparate; mode <= envelopeMarks; mode++ {
				s := checkEnvelope(t, r, w, p, j, mode)
				if s.fallback {
					fallback++
				} else {
					ok++
				}
				high += s.high
				changed += s.changed
			}
		}
	}
	if min(fallback, ok, high, changed) == 0 {
		t.Fatal(fallback, ok, high, changed)
	}
}

func TestEnvelopeStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_ENVELOPE") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("envelope-work,case,seed,m,k,n,right,method,macs,smallest,largest,blocks,alarms,entries,expected_min,expected_max,high,wide,overlap,words,possible,parity,changed,direct")
	for _, tc := range envelopeCases() {
		r := drawRows(tc)
		w := r.tripleWork()
		p := r.marginGroups(r.supports(), false).overwrite(r.k, r.n)
		if len(p.groups) == 0 {
			t.Fatal("pair", tc)
		}
		for mode := envelopeSeparate; mode <= envelopeMarks; mode++ {
			name := []string{"alias", "caps", "whole", "envelope", "marks"}[mode]
			if mode == envelopeMarks && r.n%(16*traceWidth()) != 0 {
				t.Fatal("partial marks expectation")
			}
			minw, maxw := r.n, 0
			lo, hi := 0., 0.
			for _, g := range p.groups {
				width := g.width(mode, r.n)
				minw, maxw = min(minw, width), max(maxw, width)
				if mode != envelopeSeparate {
					lo += envelopeExpected(g.lower, width, r.n)
					hi += envelopeExpected(g.upper, width, r.n)
				}
			}
			if mode == envelopeSeparate {
				lo, hi = -1, -1
			}
			for j := range r.b {
				st := checkEnvelope(t, r, w, p, j, mode)
				fmt.Printf("envelope-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%.9f,%.9f,%d,%d,%d,%d,%d,%d,%d,%d\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, int64(r.m/3)*int64(r.k)*int64(r.n),
					minw, maxw, st.blocks, st.rescans, st.entries, lo, hi, st.high, st.wide, st.overlap, st.words, st.possible, st.parity, st.changed, st.direct)
			}
		}
		runtime.GC()
	}
}
