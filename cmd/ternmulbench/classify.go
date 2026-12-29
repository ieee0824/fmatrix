//go:build darwin || linux

package main

import "fmatrix/internal/tritcarry"

var classificationNames = []string{"pack", "packscalar", "packscan", "packnibble", "scalar", "scan", "nibble", "copynibble"}

// Only the four pack* methods start from row-major trits. The remaining
// methods all classify the same, immutable packed buffer. Zero mask bytes
// for uniform input are deliberate. All results are used for verification.
func classificationEngine(x *input, name string, earlier map[string]*engine) *engine {
	switch name {
	case "pack":
		base := radixEngine(x, "look30", nil)
		base.name = name
		return base
	case "copynibble":
		copy := *earlier["nibble"]
		copy.name = name
		return &copy
	}
	base := earlier["pack"]
	e := &engine{name: name, c: base.c}
	source := base.views.lookup
	var check func(*tritcarry.WidePlan) (tritcarry.Linear28, error)
	switch name {
	case "packscalar", "scalar":
		check = (*tritcarry.WidePlan).CheckLinear28
	case "packscan", "scan":
		check = (*tritcarry.WidePlan).ScanLinear28
	case "packnibble", "nibble":
		check = (*tritcarry.WidePlan).NibbleLinear28
	default:
		panic("classification name")
	}
	p := checked(check(&source))
	e.left = int64(p.Bytes())
	if name == "scalar" || name == "scan" || name == "nibble" {
		// All three source plans share the same bytes even when the
		// pack methods move the plan held by the anchor.
		fixed := earlier["pack"].views.lookup
		if name != "scalar" {
			fixed = earlier["scalar"].views.lookup
		}
		e.views = &radixViews{lookup: fixed}
		e.pack = func() { p = checked(check(&fixed)) }
		e.pack()
	} else {
		e.pack = func() { base.pack(); p = checked(check(&base.views.lookup)) }
	}
	e.run = func(i int) { must(p.Mul(e.c, x.right(i), x.n)) }
	e.batch = e.repeat
	return e
}
