//go:build darwin || linux

package main

import (
	"fmatrix/internal/tritcarry"
	"fmatrix/internal/tritspan"
)

// Pair readers of the same format on precisely the same left, right and
// output buffers. Only the maximum strip height changes on this path.
func stripEngine(x *input, name string, earlier map[string]*engine) *engine {
	anchor, rows := name, 10
	switch name {
	case "same9":
		v := *earlier["nine18"]
		v.name = name
		return &v
	case "nine18":
		rows = 18
	case "nine36":
		anchor, rows = "nine18", 36
	case "same48":
		v := *earlier["b48"]
		v.name = name
		return &v
	case "b16":
		rows = 16
	case "b48":
		anchor, rows = "b16", 48
	case "s30":
		anchor, rows = "s10", 30
	case "f40":
		anchor, rows = "f10", 40
	case "o40":
		rows = 40
	case "o30":
		rows = 30
	}
	m, k, n := x.m, x.k, x.n
	e := &engine{name: name}
	if anchor != name {
		if earlier[anchor] == nil {
			panic("strip needs its baseline")
		}
		*e = *earlier[anchor]
		e.name = name
	} else {
		c := make([]int32, m*n)
		e.c = c
		if name == "nine18" {
			var p *tritcarry.NinePlan
			e.pack = func() { p = checked(tritcarry.PackNine(x.a, m, k)) }
			e.pack()
			w := make([]int8, p.WorkLen(n))
			e.left, e.scratch = int64(p.Bytes()), int64(len(w))
			e.stream = func(i, h int) { must(p.Mul(c, x.right(i), n, h, w)) }
		} else if name == "b16" {
			var p *tritspan.Plan
			e.pack = func() { p = checked(tritspan.Pack(x.a, m, k)) }
			e.pack()
			e.left = int64(p.Bytes())
			e.stream = func(i, h int) { must(p.MulStream(c, x.right(i), n, h)) }
		} else {
			var p *tritcarry.WidePlan
			code := tritcarry.Half87
			if name == "s10" || name == "o30" {
				code = tritcarry.Six
			}
			overlap := name == "o40" || name == "o30"
			e.pack = func() { p = checked(tritcarry.PackColumns(x.a, m, k, code, overlap)) }
			e.pack()
			e.left = int64(p.Bytes())
			e.stream = func(i, h int) { must(p.MulStream(c, x.right(i), n, h)) }
		}
	}
	e.run = func(i int) { e.stream(i, rows) }
	e.batch = func(reps int) {
		for range reps {
			for j := range rights {
				e.run(j)
			}
		}
	}
	return e
}
