//go:build darwin || linux

package main

import "fmatrix/internal/tritcarry"

// Both readers always use the same input, output and scratch addresses.
// A single common packing routine refreshes both views even in a pack trial.
type radixViews struct {
	lookup, shift tritcarry.WidePlan
	work          []int8
}

func radixEngine(x *input, name string, earlier map[string]*engine) *engine {
	anchor, height := "look", 0
	if x.n <= 2 {
		anchor = "look30"
		switch name {
		case "look10", "sh10":
			height = 10
		case "look30", "sh30", "same30":
			height = 30
		case "look40", "sh40":
			height = 40
		default:
			panic("invalid radix stream")
		}
	} else if name != "look" && name != "shift" && name != "samelook" {
		panic("invalid radix panel")
	}
	e := &engine{name: name}
	if name != anchor {
		base := earlier[anchor]
		if base == nil || base.views == nil {
			panic("radix anchor missing")
		}
		*e = *base
		e.name = name
		if name == "samelook" || name == "same30" {
			return e
		}
	} else {
		v := new(radixViews)
		e.views = v
		e.c = make([]int32, x.m*x.n)
		e.pack = func() {
			p := checked(tritcarry.PackColumns(x.a, x.m, x.k, tritcarry.Lookup28, false))
			v.lookup = *p
			v.shift = checked(p.WithRadix28(tritcarry.Shift28))
		}
		e.pack()
		e.left = int64(v.lookup.Bytes())
		if height == 0 {
			v.work = make([]int8, v.lookup.WorkLen(x.n))
			e.scratch = int64(len(v.work))
		}
	}
	p := &e.views.lookup
	switch name {
	case "shift", "sh10", "sh30", "sh40":
		p = &e.views.shift
	}
	c, n, w := e.c, x.n, e.views.work
	if height == 0 {
		e.run = func(i int) { must(p.Mul(c, x.right(i), n, w)) }
	} else {
		e.run = func(i int) { must(p.MulStream(c, x.right(i), n, height)) }
	}
	e.batch = func(reps int) {
		for range reps {
			for i := range rights {
				e.run(i)
			}
		}
	}
	return e
}
