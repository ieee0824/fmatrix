//go:build darwin || linux

package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"time"
	"unsafe"

	"fmatrix/internal/single"
	"fmatrix/internal/tritvector"
)

type foldReader struct {
	*engine
	leftAt, workAt, outAt int
}

func foldCases() (cases []shape) {
	for _, m := range []int{2032, 2040, 2048, 2056} {
		cases = append(cases, shape{"edges", m, 384, 2}, shape{"first", m, 128, 2})
	}
	for _, k := range []int{256, 384, 1024, 4096} {
		for _, m := range []int{23, 80, 509, 2040, 4096} {
			cases = append(cases, shape{"extend", m, k, 2})
		}
	}
	return
}

// Make the number of products independent of both method and position.
func foldCount(q shape) int {
	return max(1, min(4096, (48*2040*384)/(q.m*q.k)))
}

func foldPlans(x *input, offset int) []*tritvector.Plan {
	if x.m < 1 || x.m > 4096 || x.k <= 0 || x.k%128 != 0 || x.n != 2 || offset < 0 || offset >= pageBytes {
		panic("fold geometry")
	}
	size := 32 * x.m
	var p []*tritvector.Plan
	panel := make([]int8, 128*x.m)
	for j := 0; j < x.k; j += 128 {
		for r := range x.m {
			copy(panel[r*128:][:128], x.a[r*x.k+j:][:128])
		}
		data := make([]byte, size+2*pageBytes)
		addr := int(uintptr(unsafe.Pointer(&data[0])) % pageBytes)
		skip := (pageBytes-addr)%pageBytes + offset
		storage := data[skip : skip+size : skip+size]
		if int(uintptr(unsafe.Pointer(&storage[0]))%pageBytes) != offset {
			panic("left position")
		}
		base := checked(tritvector.Pack(panel, x.m, 2048))
		p = append(p, checked(base.CopyInto(storage)))
	}
	return p
}

func foldAt(x *input, p []*tritvector.Plan, a int, name string, mode byte, d, w []int32) *foldReader {
	e := &engine{name: name, c: d, left: int64(x.m * x.k / 4), scratch: int64(4 * len(w))}
	e.run = func(idx int) {
		b := x.right(idx)
		must(p[0].Mul2(d, b[:256]))
		for _, block := range p[1:] {
			b = b[256:]
			if mode == 'f' {
				must(block.Add2(d, b[:256]))
				continue
			}
			must(block.Mul2(w, b[:256]))
			if mode == 'v' {
				foldVector(d, w)
			} else {
				foldScalar(d, w)
			}
		}
	}
	e.batch = func(reps int) {
		for range reps {
			for j := range rights {
				e.run(j)
			}
		}
	}
	work := -1
	if len(w) != 0 {
		work = pageOffset(w)
	}
	return &foldReader{e, a, work, pageOffset(d)}
}

//go:noinline
func foldScalar(d, w []int32) {
	for i, v := range w {
		d[i] += v
	}
}

func folds(x *input, reverse bool) (out []*foldReader) {
	size := 2 * x.m
	pitch := ((size+pageBytes/4-1)/(pageBytes/4) + 1) * (pageBytes / 4)
	mem := alignedWords(2 * pitch)
	work, dst := mem[:pitch:pitch], mem[pitch:]
	if reverse {
		work, dst = dst, work
	}
	// Both regions are reused by all methods and all left offsets. Only
	// the active placement needs to be disjoint while its run is in flight.
	shifts := []int{0, 16320}
	lefts := []int{0, 64, 8192}
	if x.band == "extend" {
		shifts = []int{0}
		lefts = []int{0}
	}
	for j := range lefts {
		a := lefts[j]
		if reverse {
			a = lefts[len(lefts)-1-j]
		}
		p := foldPlans(x, a)
		for _, d := range shifts {
			z := dst[d/4 : d/4+size : d/4+size]
			f := foldAt(x, p, a, fmt.Sprintf("f%d_d%d", a, d), 'f', z, nil)
			out = append(out, f)
			if x.k == 128 {
				continue
			}
			for _, w := range shifts {
				tmp := work[w/4 : w/4+size : w/4+size]
				for _, mode := range []byte{'s', 'v'} {
					out = append(out, foldAt(x, p, a, fmt.Sprintf("%c%d_d%d_w%d", mode, a, d, w), mode, z, tmp))
				}
			}
		}
	}
	for _, r := range out {
		if r.name == "f0_d0" {
			e := *r.engine
			e.name = "alias"
			dup := *r
			dup.engine = &e
			return append(out, &dup)
		}
	}
	panic("missing fold control")
}

func runFolds(phase string, seed, series uint64, pairs int, target, probe time.Duration) {
	if phase != "mul" && phase != "verify" {
		panic("fold comparison requires mul or verify")
	}
	cases := foldCases()
	order := rand.New(rand.NewPCG(series, seed)).Perm(len(cases))
	out := single.NewOutput(os.Stdout, "case", "band", "m", "k", "n", "seed", "order_seed", "series", "phase", "per_rep", "left_B", "work_B", "sha256", "order", "left_mod", "tmp_mod", "dst_mod")
	for _, ix := range order {
		q := cases[ix]
		x := makeInput(q, seed)
		group := folds(x, series%2 == 0)
		var methods []single.Method
		byName := make(map[string]*foldReader)
		for _, e := range group {
			if byName[e.name] != nil {
				panic("duplicate fold name")
			}
			e.verify(x)
			byName[e.name] = e
			methods = append(methods, single.Method{Name: e.name, Run: func() { e.batch(foldCount(q)) }, Cap: 1})
		}
		if phase == "verify" {
			continue
		}
		tag := 971*series + uint64(ix)
		run := single.Schedule{Pairs: pairs, Target: target, Probe: probe, Seed: tag}
		run.Run(methods, func(sample single.Sample) {
			if sample.Reps != 1 {
				panic("unequal fold repetitions")
			}
			e := byName[sample.Method]
			out.Add(sample, q.id(), q.band, q.m, q.k, q.n, seed, tag, series, phase, rights*foldCount(q), e.left, e.scratch, x.digest, series%2, e.leftAt, e.workAt, e.outAt)
		})
		for _, e := range group {
			e.verify(x)
		}
		out.Flush()
	}
	fmt.Fprintln(os.Stderr, "verified", len(cases), "fold cases")
}
