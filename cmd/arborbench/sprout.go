//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/hex"
	"runtime"
	"strconv"
	"strings"
	"time"

	"fmatrix/internal/arbor"
)

type sproutAnswer struct {
	base  arbor.Recipe
	terms int
	extra []byte
	after int
}

func natural(v string) int {
	n, e := strconv.Atoi(v)
	insist(e == nil && n >= 0, "natural")
	return n
}

func bindSprout(data []problem) {
	labels = []string{"center", "sized", "quick", "extend", "combined", "joined"}
	rows := records("results/row-order/sprout/cases.csv")
	extra := records("results/row-order/pairs512/extra.csv")
	insist(len(rows) == len(data) && len(data) == len(extra) && len(labels) == maxMethods, "sprout roster")
	for i := range data {
		p := &data[i]
		s := strings.TrimPrefix(p.name, "arbor-")
		r, x := rows[i], extra[i]
		insist(r[0] == "sprout-"+s && x[0] == "pairs512-"+s && natural(r[1]) == p.m, "sprout case")
		want := &sproutAnswer{base: p.want[arbor.Center], terms: natural(r[17]), after: natural(x[3])}
		var err error
		want.extra, err = hex.DecodeString(x[4])
		insist(err == nil && natural(x[1]) == want.base.Count() && 2*natural(x[2]) == len(want.extra) &&
			len(want.extra) <= 512 && want.terms <= 64*p.m && want.after <= want.terms, "sprout reference")
		p.sprout = want
	}
}

func (p *problem) runSprout(id, reps int) sample {
	var a, b runtime.MemStats
	var out [64]sproutAnswer
	want := p.sprout
	runtime.GC()
	runtime.ReadMemStats(&a)
	before := control()
	var err error
	c := cpu()
	start := time.Now()
	for i := range reps {
		x := &out[i]
		switch id {
		case 0:
			x.base, err = arbor.DesignOne(p.a, p.m, 128, arbor.Center)
		case 1:
			x.base, x.terms, err = arbor.DesignSized(p.a, p.m, 128)
		case 2:
			x.base, x.terms, err = arbor.QuickSized(p.a, p.m, 128)
		case 3:
			x.extra, x.after, err = arbor.ExtendSized(p.a, p.m, 128, &want.base, want.terms)
		case 4:
			x.base, x.terms, err = arbor.QuickSized(p.a, p.m, 128)
			if err == nil {
				x.extra, x.after, err = arbor.ExtendSized(p.a, p.m, 128, &x.base, x.terms)
			}
		case 5:
			x.base, x.terms, x.extra, x.after, err = arbor.QuickExtended(p.a, p.m, 128)
		default:
			panic("unknown search")
		}
		if err != nil {
			panic(err)
		}
	}
	elapsed := time.Since(start).Nanoseconds()
	used := cpu() - c
	after := control()
	runtime.ReadMemStats(&b)
	insist(b.NumGC == a.NumGC, "unexpected GC")
	insist(p.want[arbor.Center] == want.base, "changed input")
	for i := range reps {
		x := &out[i]
		if id != 3 {
			insist(x.base == want.base, "different base")
			if id != 0 {
				insist(x.terms == want.terms, "different terms")
			}
		}
		if id >= 3 {
			insist(x.after == want.after && bytes.Equal(x.extra, want.extra), "different extension")
		}
	}
	return sample{before, after, elapsed, used, b.TotalAlloc - a.TotalAlloc}
}
