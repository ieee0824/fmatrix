//go:build darwin || linux

package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"time"
	"unsafe"

	"fmatrix/internal/single"
	"fmatrix/ternary"
)

// One count is four independent products. Match all methods exactly,
// including aliases, rather than calibrating a separate count per label.
const fixedGroups = 48
const pageBytes = 16384

type positionSlot struct {
	p   *ternary.Plan
	w   ternary.Workspace
	dst []int32
}

type positionMethod struct {
	*engine
	plan         int
	work, output int
}

func pageOffset(buf []int32) int {
	return int(uintptr(unsafe.Pointer(&buf[0])) % pageBytes)
}

func alignedWords(count int) []int32 {
	src := make([]int32, count+pageBytes/4)
	skip := (pageBytes - pageOffset(src)) % pageBytes / 4
	return src[skip : skip+count : skip+count]
}

func atPosition(x *input, name string, v positionSlot, slot int) *positionMethod {
	p, w, d := v.p, v.w, v.dst
	e := &engine{name: name, c: d, left: int64(p.Bytes()), scratch: checked(p.Sizes(2)).Bytes()}
	e.run = func(i int) { must(p.Mul(d, x.right(i), 2, w)) }
	e.batch = func(reps int) {
		for range reps {
			for j := range rights {
				e.run(j)
			}
		}
	}
	return &positionMethod{e, slot, pageOffset(w.Output), pageOffset(d)}
}

func positions(x *input, reverse bool) []*positionMethod {
	if x.k != 384 || x.n != 2 {
		panic("position geometry")
	}
	var data []*positionMethod
	size := x.m * x.n
	slot := func() positionSlot {
		d := make([]int32, size)
		p := checked(ternary.Pack(x.a, x.m, x.k, ternary.Options{Strategy: ternary.Vector}))
		s := checked(p.Sizes(x.n))
		if s.Output != size || s.Right != 0 || s.Table != 0 {
			panic("position scratch changed")
		}
		return positionSlot{p, s.Make(), d}
	}
	label := func(d int) int {
		if reverse {
			return 1 - d
		}
		return d
	}
	switch x.band {
	case "swap":
		var a [2]positionSlot
		for i := range 2 {
			a[label(i)] = slot()
		}
		for z := range 8 {
			p, w, c := z>>2, z>>1&1, z&1
			v := positionSlot{a[p].p, a[w].w, a[c].dst}
			data = append(data, atPosition(x, fmt.Sprintf("p%dw%dd%d", p, w, c), v, label(p)))
		}
	case "stride":
		p := checked(ternary.Pack(x.a, x.m, x.k, ternary.Options{Strategy: ternary.Vector}))
		s := checked(p.Sizes(x.n))
		if s.Output != size || s.Right != 0 || s.Table != 0 {
			panic("position scratch changed")
		}
		// The same two disjoint regions back all displacement variants.
		// Each region can accommodate a full page of slack before its slice.
		words := pageBytes / 4
		stride := ((size+words-1)/words + 1) * words
		buf := alignedWords(2 * stride)
		parts := [2][]int32{buf[:stride:stride], buf[stride:]}
		add := func(name string, ow, od int) {
			w := parts[label(0)][ow/4 : ow/4+size : ow/4+size]
			d := parts[label(1)][od/4 : od/4+size : od/4+size]
			if pageOffset(w) != ow || pageOffset(d) != od {
				panic("position offset")
			}
			data = append(data, atPosition(x, name, positionSlot{p, ternary.Workspace{Output: w}, d}, 0))
		}
		add("aligned", 0, 0)
		for _, delta := range []int{64, 128, 256, 512, 2048, 4096, 8192, 16320} {
			add(fmt.Sprintf("w%d", delta), delta, 0)
			add(fmt.Sprintf("d%d", delta), 0, delta)
		}
	default:
		panic("invalid position family")
	}
	// The alias runs exactly the same closure on the very same storage.
	dup := *data[0].engine
	dup.name = "alias"
	record := *data[0]
	record.engine = &dup
	return append(data, &record)
}

func (p *positionMethod) fixed() single.Method {
	run := func() { p.batch(fixedGroups) }
	return single.Method{Name: p.name, Run: run, Cap: 1}
}

func runPositions(phase string, seed, series uint64, pairs int, target, probe time.Duration) {
	if phase != "verify" && phase != "mul" {
		panic("positions only measure the product")
	}
	schedule := positionCases()
	order := rand.New(rand.NewPCG(series, seed)).Perm(len(schedule))
	out := single.NewOutput(os.Stdout, "case", "band", "m", "k", "n", "seed", "order_seed", "series", "phase", "per_rep", "left_B", "work_B", "sha256", "order", "plan_slot", "tmp_mod", "dst_mod")
	reverse := series%2 == 0
	for _, ix := range order {
		q := schedule[ix]
		x := makeInput(q, seed)
		variants := positions(x, reverse)
		group := make([]single.Method, 0, len(variants))
		byName := map[string]*positionMethod{}
		for _, e := range variants {
			e.verify(x)
			group = append(group, e.fixed())
			byName[e.name] = e
		}
		if phase != "verify" {
			sequence := series*971 + uint64(ix)
			sch := single.Schedule{Pairs: pairs, Target: target, Probe: probe, Seed: sequence}
			sch.Run(group, func(sample single.Sample) {
				if sample.Reps != 1 {
					panic("unequal position batches")
				}
				e := byName[sample.Method]
				out.Add(sample, q.id(), q.band, q.m, q.k, q.n, seed, sequence, series, phase, rights*fixedGroups, e.left, e.scratch, x.digest, series%2, e.plan, e.work, e.output)
			})
			for _, e := range variants {
				e.verify(x)
			}
			out.Flush()
		}
	}
	fmt.Fprintln(os.Stderr, "verified", len(order), "position cases")
}

func positionCases() []shape {
	var out []shape
	for _, m := range []int{2032, 2040, 2048, 2056} {
		for _, kind := range []string{"swap", "stride"} {
			out = append(out, shape{kind, m, 384, 2})
		}
	}
	return out
}
