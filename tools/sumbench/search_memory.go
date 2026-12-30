package main

func (s searchTrial) live() {
	_, a := mergeCompiled(s.sample, "tree")
	p, e := a.FirstUse()
	die(e)
	h := p.DirectWorkLen()
	last := h
	var area uint64
	for _, d := range []int{0, 1, 2, 3, 4} {
		q, z, e := a.FirstUseWindow(d, 1<<40)
		die(e)
		st := q.Stats()
		check(st.Additions == s.best.adds && st.Multiplies == s.best.muls &&
			q.TransposeStats().Additions == a.TransposeStats().Additions, s.name+" first counts")
		check(z.Initial == h && z.Peak == q.DirectWorkLen() && z.Peak <= last &&
			(d == 0 || z.Peak < last || z.Area <= area), s.name+" window objective")
		if d == 0 {
			check(z.InitialArea == z.Area && z.Travel == 0 && z.OrderBytes == 0, s.name+" identity")
		}
		last, area = z.Peak, z.Area
		for _, b := range s.runs {
			b.method("first", plan{mul: q.MulDirect, fixed: true, words: q.DirectWorkLen()})
		}
		s.record(d, z.Radius, z.States, z.Checks, h, z.Peak, z.InitialArea, z.Area, z.Travel, z.Moved, z.OrderBytes,
			st.IndexBytes, q.RetainedBytes(), 8*q.DirectWorkLen(), q.Layout().Tail)
	}
}

func (s searchTrial) capacity() {
	_, a := mergeCompiled(s.sample, "tree")
	p, e := a.FirstUse()
	die(e)
	z, e := a.BoundaryCuts()
	die(e)
	check(z.FirstLive == p.DirectWorkLen() && z.Shared == p.Layout().Shared &&
		z.SharedProducts == p.Layout().SharedProducts, s.name+" first vs cuts")
	f, g := uint64(0), uint64(0)
	for i, y := range z.First {
		check(y >= z.Minimum[i] && z.Minimum[i] >= 0, s.name+" prefix bound")
		f += uint64(y)
		g += uint64(z.Minimum[i])
	}
	one, e := a.SlotBounds(1)
	die(e)
	two, e := a.SlotBounds(2)
	die(e)
	four, e := a.SlotBounds(4)
	die(e)
	check(one.FullReuse == uint64(s.best.adds) && one.Named == z.Shared && one.FullSlots <= z.FirstLive &&
		(p.Stats().Multiplies > 0 || one.FullSlots == z.FirstLive) &&
		one.Lower == one.Upper && one.Upper >= two.Lower && two.Upper >= four.Lower &&
		one.FullReuse <= four.Lower && one.FullReuse <= two.Lower &&
		two.Lower <= two.Upper && four.Lower <= four.Upper && one.NoReuse >= one.Upper, s.name+" capacity bound")
	s.record(z.Shared, z.SharedProducts, one.FullSlots, one.NoReuse, one.Upper, two.Lower, two.Upper,
		four.Lower, four.Upper, z.FirstLive, z.Live, f, g, z.Eligible, z.Advanced, z.Detached)
}
