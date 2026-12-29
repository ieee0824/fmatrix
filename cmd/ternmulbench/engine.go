package main

import (
	"fmt"
	"runtime"

	"fmatrix/internal/single"
	"fmatrix/internal/tritcarry"
	"fmatrix/internal/tritdense"
	"fmatrix/internal/tritduo"
	"fmatrix/internal/tritlane"
	"fmatrix/internal/tritspan"
	"fmatrix/internal/tritvector"
	"fmatrix/lowbit"
	"fmatrix/ternary"
)

type engine struct {
	name          string
	left, scratch int64
	pack          func()
	run           func(int)
	batch         func(int)
	c             []int32
	fp            []float32
	blocked       func(int)
	scans         [3]func(int)
	stream        func(idx, rows int)
	views         *radixViews
	linear        *tritcarry.Linear28
	asLookup      func(int)
}

func checked[T any](x T, err error) T { must(err); return x }
func must(err error) {
	if err != nil {
		panic(err)
	}
}

// twin is an exact negative control: it shares the prepared left, output,
// workspace, packer and computation closure. A separate alias/auto control
// still measures the effect of constructing the same plan a second time.
func scheduledEngine(x *input, name string, earlier map[string]*engine) *engine {
	switch name {
	case "pack", "packscalar", "packscan", "packnibble", "scalar", "scan", "nibble", "copynibble":
		return classificationEngine(x, name, earlier)
	case "fastrepair", "delayed", "pairfix", "copypairfix":
		return patchEngine(x, name, earlier)
	case "scan64", "indexedall", "indexed", "copyindex", "indexlookup":
		return routingEngine(x, name, earlier)
	case "repair", "orient", "copyorient", "orientlookup", "signedcsr":
		return rescueEngine(x, name, earlier)
	case "linear", "copylinear", "splitlookup":
		return linearEngine(x, name, earlier)
	case "apart", "pairs", "together", "copytogether":
		key := "fringe"
		if name == "copytogether" {
			key = "together"
		}
		v := *earlier[key]
		v.name = name
		if name != "copytogether" {
			switch name {
			case "apart":
				v.run = v.scans[0]
			case "pairs":
				v.run = v.scans[1]
			case "together":
				v.run = v.scans[2]
			}
			v.batch = v.repeat
		}
		return &v
	case "copyfringe", "fringe128":
		// Keep even the output and scratch addresses fixed when
		// changing only the number of columns per accumulation.
		v := *earlier["fringe"]
		v.name = name
		if name == "fringe128" {
			v.run = v.blocked
			v.batch = v.repeat
		}
		return &v
	case "copycover":
		v := *earlier["cover"]
		v.name = name
		return &v
	case "look", "shift", "samelook", "look10", "look30", "look40", "sh10", "sh30", "sh40", "same30":
		return radixEngine(x, name, earlier)
	case "nine18", "nine36", "same9", "b16", "b48", "same48", "s10", "s30", "f10", "f40", "o30", "o40":
		return stripEngine(x, name, earlier)
	}
	if name == "again" {
		v := *earlier["added"]
		v.name = name
		return &v
	}
	if name != "twin" {
		return build(x, name)
	}
	e := earlier["short"]
	if e == nil {
		panic("twin requires a preceding short")
	}
	v := *e
	v.name = name
	return &v
}
func build(x *input, name string) *engine {
	e := &engine{name: name}
	m, k, n := x.m, x.k, x.n
	c := make([]int32, m*n)
	e.c = c
	switch name {
	case "fringe":
		var p *tritcarry.FringePlan
		e.pack = func() { p = checked(tritcarry.PackFringe(x.a, m, k)) }
		e.pack()
		w := make([]int8, p.WorkLen(n))
		e.left, e.scratch = int64(p.Bytes()), int64(len(w))
		e.run = func(i int) { must(p.Mul(c, x.right(i), n, w)) }
		e.blocked = func(i int) { must(p.MulChunked(c, x.right(i), n, w)) }
		e.scans[0] = func(i int) { must(p.MulApart(c, x.right(i), n, w)) }
		e.scans[1] = func(i int) { must(p.MulPairs(c, x.right(i), n, w)) }
		e.scans[2] = func(i int) { must(p.MulTogether(c, x.right(i), n, w)) }
	case "route":
		var p *tritcarry.EdgePlan
		e.pack = func() { p = checked(tritcarry.PackEdge(x.a, m, k, n)) }
		e.pack()
		w := make([]int8, p.WorkLen())
		e.left, e.scratch = int64(p.Bytes()), int64(len(w))
		e.run = func(i int) { must(p.Mul(c, x.right(i), w)) }
	case "cover":
		var p *tritcarry.CoverPlan
		e.pack = func() { p = checked(tritcarry.PackCover(x.a, m, k)) }
		e.pack()
		w := make([]int8, p.WorkLen(n))
		e.left, e.scratch = int64(p.Bytes()), int64(len(w))
		e.run = func(i int) { must(p.Mul(c, x.right(i), n, w)) }
	case "auto", "alias", "direct", "added", "four", "fixed", "pooled":
		opts := ternary.Options{}
		if name == "direct" {
			opts.Strategy = ternary.Vector
		}
		if name == "added" {
			opts.Strategy = ternary.VectorAdd
		}
		if name == "fixed" {
			opts.Strategy = ternary.Fixed
		}
		if name == "pooled" {
			opts.Strategy = ternary.Pooled
		}
		var p *ternary.Plan
		e.pack = func() { p = checked(ternary.Pack(x.a, m, k, opts)) }
		e.pack()
		e.left = int64(p.Bytes())
		if name == "four" {
			if n >= 4 {
				panic("only for n<4")
			}
			s := checked(p.Sizes(4))
			w := s.Make()
			r := make([]int8, k*4)
			z := make([]int32, m*4)
			e.scratch = s.Bytes() + int64(len(r)+4*len(z))
			e.run = func(idx int) {
				b := x.right(idx)
				for i := range k {
					copy(r[i*4:i*4+n], b[i*n:i*n+n])
				}
				must(p.Mul(z, r, 4, w))
				for i := range m {
					copy(c[i*n:i*n+n], z[i*4:i*4+n])
				}
			}
			break
		}
		s := checked(p.Sizes(n))
		w := s.Make()
		e.scratch = s.Bytes()
		e.run = func(idx int) { must(p.Mul(c, x.right(idx), n, w)) }
	case "body", "wide":
		if k != 128 || n > 4 || name == "wide" && n != 4 {
			panic("need m-by-128 and n<=4, or n=4 for wide")
		}
		var p *tritvector.Plan
		e.pack = func() { p = checked(tritvector.Pack(x.a, m, 4096)) }
		e.pack()
		e.left = int64(p.Bytes())
		switch {
		case n == 1:
			e.run = func(i int) { must(p.Mul1(c, x.right(i))) }
		case n == 2:
			e.run = func(i int) { must(p.Mul2(c, x.right(i))) }
		case n == 3:
			e.run = func(i int) { must(p.Mul3(c, x.right(i))) }
		case name == "wide":
			e.run = func(i int) { must(p.Mul4Wide(c, x.right(i))) }
		default:
			e.run = func(i int) { must(p.Mul4(c, x.right(i), nil)) }
		}
	case "halves", "short", "six", "over5", "over6", "over84":
		var p *tritcarry.WidePlan
		code := tritcarry.Half87
		switch name {
		case "six", "over6":
			code = tritcarry.Six
		case "short", "over84":
			code = tritcarry.Half84
		}
		overlap := name == "over6" || name == "over5" || name == "over84"
		e.pack = func() { p = checked(tritcarry.PackColumns(x.a, m, k, code, overlap)) }
		e.pack()
		w := make([]int8, p.WorkLen(n))
		e.left, e.scratch = int64(p.Bytes()), int64(len(w))
		e.run = func(i int) { must(p.Mul(c, x.right(i), n, w)) }
	case "base4":
		var p *tritspan.Plan
		e.pack = func() { p = checked(tritspan.Pack(x.a, m, k)) }
		e.pack()
		w := make([]int8, p.WorkLen(n))
		e.left, e.scratch = int64(p.Bytes()), int64(len(w))
		e.run = func(i int) { must(p.MulWide(c, x.right(i), w, n)) }
	case "carry":
		var p *tritcarry.Plan
		e.pack = func() { p = checked(tritcarry.Pack(x.a, m, k)) }
		e.pack()
		e.left = int64(p.Bytes())
		switch n {
		case 1:
			e.run = func(i int) { must(p.Mul1(c, x.right(i))) }
		case 2:
			w := make([]int8, p.WorkLen2())
			e.scratch = int64(len(w))
			e.run = func(i int) { must(p.Mul2(c, x.right(i), w)) }
		case 4:
			w := make([]int8, p.WorkLen4())
			e.scratch = int64(len(w))
			e.run = func(i int) { must(p.Mul4(c, x.right(i), w)) }
		default:
			panic("carry expects one, two, or four columns")
		}
	case "duo", "balanced":
		if k != 128 || n > 2 {
			panic("duo expects one or two columns")
		}
		pack := tritduo.Pack
		if name == "balanced" {
			pack = tritduo.PackBalanced
		}
		var p *tritduo.Plan
		e.pack = func() { p = checked(pack(x.a, m)) }
		e.pack()
		e.left = int64(p.Bytes())
		if n == 1 {
			e.run = func(i int) { must(p.Mul1(c, x.right(i))) }
		} else {
			e.run = func(i int) { must(p.Mul2(c, x.right(i))) }
		}
	case "span", "pair":
		if k%32 != 0 || n != 4 {
			panic("span expects four columns with an inner multiple of 32")
		}
		var p *tritspan.Plan
		e.pack = func() { p = checked(tritspan.Pack(x.a, m, k)) }
		e.pack()
		w := make([]int8, p.WorkLen4())
		e.left, e.scratch = int64(p.Bytes()), int64(len(w))
		if name == "pair" {
			e.run = func(i int) { must(p.Mul4Pair(c, x.right(i), w)) }
		} else {
			e.run = func(i int) { must(p.Mul4(c, x.right(i), w)) }
		}
	case "lane", "dup", "rows":
		if k != 128 || n != 1 {
			panic("need one right column of height 128")
		}
		if name == "rows" {
			var p *tritlane.Rows
			e.pack = func() { p = checked(tritlane.PackRows(x.a, m)) }
			e.pack()
			e.left = int64(p.Bytes())
			e.run = func(i int) { must(p.Mul1(c, x.right(i))) }
			break
		}
		var p *tritlane.Plan
		e.pack = func() { p = checked(tritlane.Pack(x.a, m)) }
		e.pack()
		e.left = int64(p.Bytes())
		if name == "dup" {
			e.run = func(i int) { must(p.Mul1Dup(c, x.right(i))) }
		} else {
			e.run = func(i int) { must(p.Mul1(c, x.right(i))) }
		}
	case "pinned":
		if n != 1 || k != 128 {
			panic("pinned control needs a single column of 128 elements")
		}
		var p *tritdense.Plan
		e.pack = func() { p = checked(tritdense.Pack(x.a, m, k)) }
		e.pack()
		e.left = int64(p.Bytes())
		e.run = func(idx int) { must(p.MulPinned(c, x.right(idx))) }
	case "row8":
		// The owned baseline keeps the original order. A caller that
		// already owns A can also call MulRows directly without the copy.
		var a []int8
		e.pack = func() { a = append([]int8(nil), x.a...) }
		e.pack()
		e.left = int64(len(a))
		e.run = func(i int) { must(tritdense.MulRows(c, a, x.right(i), m, k, n)) }
	case "dense":
		var p *tritdense.Plan
		e.pack = func() { p = checked(tritdense.Pack(x.a, m, k)) }
		e.pack()
		s := checked(p.Sizes(n))
		w := s.Make()
		e.left, e.scratch = int64(p.Bytes()), s.Bytes()
		e.run = func(idx int) { must(p.Mul(c, x.right(idx), n, w)) }
	case "vec2", "vec4", "vec8":
		width := int(name[3] - '0')
		var p *lowbit.Left
		e.pack = func() { p = checked(lowbit.PackLeft(x.a, m, k, width)) }
		e.pack()
		e.left = p.Bytes()
		if n == 1 {
			e.run = func(idx int) { must(p.MulVec(c, x.right(idx))) }
			break
		}
		r, z := make([]int8, k), make([]int32, m)
		e.scratch = int64(k + 4*m)
		e.run = func(idx int) {
			b := x.right(idx)
			for j := range n {
				for h := range k {
					r[h] = b[h*n+j]
				}
				must(p.MulVec(z, r))
				for i, v := range z {
					c[i*n+j] = v
				}
			}
		}
	case "tile4", "tile8":
		width := int(name[4] - '0')
		var p *lowbit.TileLeft
		e.pack = func() { p = checked(lowbit.PackTileLeft(x.a, m, k, width)) }
		e.pack()
		w := checked(lowbit.NewTileWorkspace(k, n))
		e.left, e.scratch = p.Bytes(), w.Bytes()
		e.run = func(idx int) { must(p.MulFresh(c, x.right(idx), w)) }
	case "blas":
		if single.BLASSequence == nil {
			panic("BLAS requested without the accelerate build tag")
		}
		var a []float32
		e.pack = func() { a = floats(x.a) }
		e.pack()
		b := floats(x.b)
		z := make([]float32, len(c))
		e.c, e.fp = nil, z
		e.left = 4 * int64(len(a))
		e.run = func(idx int) {
			r := b[k*n*idx : k*n*(idx+1)]
			if n == 1 {
				single.SGEMV(z, a, r, m, k, k)
			} else {
				single.SGEMM(z, a, r, m, k, n, k)
			}
		}
		// Amortize the cgo boundary across the whole sample. The
		// packing benchmark only calls e.pack and verifies via e.run.
		e.batch = single.BLASSequence(z, a, b, m, k, n, k, n == 1, rights)
	default:
		panic("unknown method: " + name)
	}
	if e.batch == nil {
		e.batch = e.repeat
	}
	return e
}

func (e *engine) repeat(reps int) {
	for range reps {
		for j := range rights {
			e.run(j)
		}
	}
}

func floats(x []int8) []float32 {
	out := make([]float32, len(x))
	for i, v := range x {
		out[i] = float32(v)
	}
	return out
}

func (e *engine) verify(x *input) {
	match := func(r int) {
		for i, v := range x.want[r] {
			if e.fp != nil && e.fp[i] != float32(v) || e.c != nil && e.c[i] != v {
				panic(fmt.Sprintf("bad product %s/%s right %d cell %d", x.id(), e.name, r, i))
			}
		}
	}
	for i := range rights {
		for j := range e.c {
			e.c[j] = 0x7fffffff
		}
		for j := range e.fp {
			e.fp[j] = 1 << 30
		}
		e.run(i)
		match(i)
	}
	e.batch(2)
	match(rights - 1)
}

// This untimed cold-pack allocation check only limits runaway batches.
// It includes Go allocation classes, descriptors and temporary slices.
func (e *engine) method(phase string) single.Method {
	if phase == "mul" {
		return single.Method{Name: e.name, Run: func() { e.batch(1) }, Batch: e.batch}
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	e.pack()
	runtime.ReadMemStats(&after)
	count := max(uint64(1), after.TotalAlloc-before.TotalAlloc)
	return single.Method{Name: e.name, Run: e.pack, Cap: int(max(uint64(1), min(8192, (24<<20)/count)))}
}
