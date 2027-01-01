//go:build goexperiment.simd

package main

import (
	"fmt"
	"os"
	"testing"

	"fmatrix/internal/single"
)

func TestOddResidualDomain(t *testing.T) {
	const size = 8195
	const top = 256 + 257*256 + 257*257*253
	lo, mid, hi := make([]float32, size), make([]float32, size), make([]float32, size)
	const bias = float32(1.5 * (1 << 23))
	u, v := float32(1.0/257), float32(1.0/66049)
	count, rounded := 0, 0
	for start := -top; start <= top; start += size {
		n := min(size, top-start+1)
		for j := range n {
			hi[j] = float32(start + j)
		}
		// Include a non-aligned tail and the in-place top digit.
		lowLimit, midLimit := 1+count%256, 1+(count/7)%256
		alarm := splitOdd(lo[:n], mid[:n], hi[:n], hi[:n], fixedOdd, lowLimit, midLimit)
		detected := false
		for j := range n {
			z := start + j
			x, y, h := int(lo[j]), int(mid[j]), int(hi[j])
			if float32(x) != lo[j] || float32(y) != mid[j] || float32(h) != hi[j] ||
				z != x+257*(y+257*h) || oddAbs(x) > 129 || oddAbs(y) > 129 || oddAbs(h) > 254 {
				t.Fatal("lost integer", z, x, y, h)
			}
			detected = detected || oddAbs(x) >= lowLimit || oddAbs(y) >= midLimit
			// Exercise a non-fused quotient on every integer even on a
			// host whose native SIMD multiply/add is fused.
			p := float32(float32(float32(z)*u)+bias) - bias
			q := float32(float32(float32(z)*v)+bias) - bias
			a, b := float32(z)-float32(p*257), p-float32(q*257)
			if int(a)+257*(int(b)+257*int(q)) != z || oddAbs(int(a)) > 129 || oddAbs(int(b)) > 129 {
				t.Fatal("unfused", z, a, b, q)
			}
			if oddAbs(int(a)) > 128 || oddAbs(int(b)) > 128 {
				rounded++
			}
			count++
		}
		if alarm != detected {
			t.Fatal(start, alarm, detected)
		}
	}
	if count != 2*top+1 || rounded == 0 {
		t.Fatal(count, rounded)
	}
	t.Logf("%d integers, %d non-centered expansions with separate rounding", count, rounded)
}

func TestOddSignalLanes(t *testing.T) {
	const n = 273
	l, m, h := make([]float32, n), make([]float32, n), make([]float32, n)
	for _, factor := range []int{1, -1, 257, -257} {
		for pos := -1; pos < n; pos++ {
			clear(h)
			if pos >= 0 {
				h[pos] = float32(factor * 67)
			}
			if got := splitOdd(l, m, h, h, fixedOdd, 67, 67); got != (pos >= 0) {
				t.Fatal(pos, factor, got)
			}
		}
	}
}

func TestOddMixedCorners(t *testing.T) {
	const n = 263
	checked := 0
	for _, a := range []int{0, 1, 63, 127, 149, 192, 216, 249, 256, 257, 329, 510} {
		for _, b := range []int{0, 22, 128, 200, 239, 253, 257, 390, 510} {
			for _, c := range []int{0, 1, 137, 183, 213, 238, 245, 253, 254, 275, 490, 880, 2047} {
				q := widestOdd(a, b, c)
				if q.low == 0 {
					continue
				}
				plan := parityPlan{height: 1, words: 1, weight: []int{a, b, c}, radix: []oddRadix{q}, rows: []uint64{1, 2}}
				plan.cols[0] = make([]uint64, n)
				l, m, h := make([]float32, n), make([]float32, n), make([]float32, n)
				var expected [n][3]int
				for i := range n {
					var z int
					for d, w := range []int{a, b, c} {
						x := max(0, w-(i/8>>d)&3)
						if i&(1<<d) != 0 {
							x = -x
						}
						expected[i][d] = x
						z += x * [3]int{1, q.low, q.low * q.middle}[d]
						plan.cols[0][i] |= uint64(x&1) << d
					}
					h[i] = float32(z)
				}
				if splitOdd(l, m, h, h, q, q.low-a, q.middle-b) {
					var s parityStats
					plan.repairRow(l, m, h, 0, 0, &s)
				}
				for i, v := range expected {
					if l[i] != float32(v[0]) || m[i] != float32(v[1]) || h[i] != float32(v[2]) {
						t.Fatal(a, b, c, q, i, v, l[i], m[i], h[i])
					}
				}
				checked += n
			}
		}
	}
	if checked < 100000 {
		t.Fatal(checked)
	}
	t.Logf("%d legal mixed triples including SIMD tails", checked)
}

func TestOddProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range []rectCase{{"one", 1, 1, 1, 1}, {"tail", 7, 115, 65, 2}, {"deep", 8, 2047, 129, 3},
		{"wide", 17, 288, 1536, 4}, {"even", 12, 320, 384, 5}, {"edge", 6, 256, 77, 6}, {"mixed", 7, 257, 129, 7}} {
		r := drawRows(c)
		if c.name == "edge" || c.name == "mixed" {
			for i := range r.a {
				r.a[i] = 1
				if i/r.k >= 2*((r.m+2)/3) && i%r.k >= 253 {
					r.a[i] = 0
				}
				if c.name == "mixed" && i/r.k%3 != 0 && i%r.k >= 250 {
					r.a[i] = 0
				}
			}
			for _, b := range r.b {
				for i := range b {
					b[i] = 1 - 2*int8(i%r.n%2)
				}
			}
			r.reference()
		}
		p := r.parityPlan(false)
		if c.name == "mixed" && (p.split != 1 || p.split == p.height) {
			t.Fatal(p.split)
		}
		if c.name == "edge" || c.name == "mixed" {
			work := r.tripleWork()
			got := p.run(r, work, 0, false)
			if got.corrected != 2*(p.height-p.split)*r.n || got.restart || !p.run(r, work, 0, true).restart {
				t.Fatal(c, got)
			}
		}
		for _, q := range makeParity(r) {
			if testing.AllocsPerRun(1, q.Run) != 0 {
				t.Fatal(c, q.Name)
			}
		}
	}
}

// The workload counters are separate from timed observations. Recording
// every SGEMM and independent oracle here takes several seconds on the host.
func TestOddStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_PARITY") != "1" || single.BLASSequence == nil {
		t.Skip("opt-in Accelerate input audit")
	}
	defer single.Start()()
	fmt.Println("odd-work,case,seed,m,k,n,right,method,triples,split,packed_macs,pair_macs,mask_bytes,rescans,suspect,queries,corrected,would_restart")
	for _, c := range parityCases() {
		r := drawRows(c)
		w := r.tripleWork()
		for _, name := range []string{"parity", "fit"} {
			p := r.parityPlan(name == "fit")
			for j, ref := range r.want {
				stats := p.run(r, w, j, false)
				for i, x := range ref {
					if w.dst[i] != float32(x) {
						t.Fatal(c, j, i)
					}
				}
				restarted := p.run(r, w, j, true).restart
				if restarted != (stats.rescans > 0) {
					t.Fatal(c, j, stats)
				}
				for i, x := range ref {
					if w.dst[i] != float32(x) {
						t.Fatal(c, j, i)
					}
				}
				fmt.Printf("odd-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t\n", c.name, c.seed, r.m, r.k, r.n, j, name, p.height-p.split, p.split,
					(p.height+p.split)*r.k*r.n, ((r.m+1)/2)*r.k*r.n, 8*(len(p.rows)+len(p.cols[j])), stats.rescans, stats.suspect, stats.queries, stats.corrected, restarted)
			}
		}
	}
}
