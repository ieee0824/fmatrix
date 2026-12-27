//go:build chainbench && !purego

package main

import (
	"slices"

	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
	"fmatrix/internal/single"
)

// Check both isolated phases against all outputs and ensure the table
// is completely written, even when a particular row set omits ranks.
func triplePhaseTrials(p *problem, dst []int32, specs []seriesPlan) []trial {
	var all []trial
	for _, phase := range []string{"fill-", "rows-"} {
		for _, s := range specs {
			name := phase + s.name
			q := s.build()
			n := q.WorkLen4()
			w := make([]uint32, n+1)
			fill, rows := indexpanel.SplitTripleBenchmark(q, dst, p.b, w[:n:n])
			verifyPhase := func() {
				for i, x := range p.want {
					dst[i] = ^x
				}
				for i := range w {
					w[i] = 0x77777777
				}
				fill()
				// Each halfword is a sum of at most 3 signed bytes.
				for _, v := range w[:n] {
					if int16(v) < -384 || int16(v) > 381 || int16(v>>16) < -384 || int16(v>>16) > 381 {
						panic("unwritten table")
					}
				}
				rows()
				if w[n] != 0x77777777 || !slices.Equal(dst, p.want) {
					panic(name)
				}
			}
			run := fill
			if phase == "rows-" {
				run = rows
			}
			all = append(all, trial{method: single.Method{Name: name, Run: run}, check: verifyPhase, left: q.Bytes(), work: int64(4 * n)})
		}
	}
	return all
}

func tripleTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), mode string) []trial {
	m, k := p.m, p.k
	circle := func(simd bool) func() method4.Plan {
		return func() method4.Plan {
			q, err := indexpanel.PackCircle(cols, m, k, 16, simd)
			if err != nil {
				panic(err)
			}
			return q.Schedule(1)
		}
	}
	specs := []seriesPlan{{name: "circle2", build: circle(true)}}
	for i, label := range []string{"triple8", "triple7"} {
		specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
			q, err := indexpanel.PackTriples(cols, m, k, 16, 8-i)
			if err != nil {
				panic(err)
			}
			return q
		}})
	}
	switch mode {
	case "row-split", "row-split-pack":
		for i, label := range []string{"split7", "line11", "split11"} {
			specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
				q, err := indexpanel.PackSeven(cols, m, k, 16, i != 1, i != 0)
				if err != nil {
					panic(err)
				}
				return q
			}})
		}
		if mode == "row-split-pack" {
			return setupBandTrials(p, dst, specs)
		}
	case "row-triple-pack":
		return setupBandTrials(p, dst, append([]seriesPlan{{name: "circle-go", build: circle(false)}}, specs...))
	case "row-triple-parts":
		return triplePhaseTrials(p, dst, specs)
	}
	add("dense", dense(), nil)
	dir, err := indexpanel.DirectPositions16(cols, m, k, 16)
	add("direct16", dir, err)
	local, err := indexpanel.PackQuotaVector(cols, m, k, 16)
	add("local6", local, err)
	add("circle2", specs[0].build(), nil)
	if mode != "row-split" {
		free, err := indexpanel.PackIntervals(cols, m, k, 16, indexpanel.FreeFour)
		add("free4", free, err)
	}
	shapes, err := indexpanel.PackShapes(cols, m, k, 16)
	add("shape4", shapes, err)
	for _, s := range specs[1:] {
		add(s.name, s.build(), nil)
	}
	return nil
}
