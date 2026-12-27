//go:build !armprobe || dualprobe

package indexpanel

// Signed upper and lower predictors share the same on-wire format,
// and therefore the exact same multiplication kernels, as RaggedPlan.
// Candidate prices are evaluated before writing any new output bytes.
type dualSearch struct {
	*raggedBuilder
	x                             []int8
	flow                          dualFlow
	widths, fullcuts, partialcuts int
}

// A single independent count per disjoint pair is a lower bound even
// before comparing any bits at equal offsets within the two stripes.
func (u *dualSearch) dualCoarse(j int, s raggedShape) radixBill {
	q := s.b
	if s.a == 2 {
		end := u.dualOnes(j, q)
		left := u.dualOnes(j, s.p)
		right := u.ones[j] - end
		// Only the zero-difference price depends on the distance and
		// it is strictly increasing in d. The count gap has d's parity.
		_, w := dualPair(q, s.p, left, end-left, right, max(right-left, left-right), u.price)
		return w
	}
	// Charge the low table to one horizontal stripe, plus the
	// maximal disjoint count-gap bound on pairs of equal-length stripes.
	prior := u.dualOnes(j, q)
	single := dualLiteral(prior, q)
	f0, f1 := 0, 0
	end := prior
	for i := 1; i < s.a; i++ {
		n := s.length(false, i)
		next := u.dualOnes(j, i*q+n)
		w := next - end
		top := prior
		if n < q {
			top = u.dualOnes(j, (i-1)*q+n) - (end - prior)
		}
		d := max(w-top, top-w)
		f0, f1 = f1, max(f1, f0+min(d, n-d))
		end, prior = next, w
		single = max(single, dualLiteral(w, n))
	}
	// W+E >= single and E >= f1.
	return radixBill{max(f1, single) + (u.price-1)*f1, f1}
}

func (u *dualSearch) try(best axisChoice, s raggedShape, unit int) axisChoice {
	current := axisChoice{score: 4 + unit*(s.a+s.b), q: s.b}
	var fees [128]radixBill
	u.widths++
	for _, j := range u.reps[:u.distinct] {
		var v radixBill
		w := u.ones[j]
		if w == u.m {
			v.units = 1
		}
		if 0 < w && w < u.m {
			v = u.dualCoarse(j, s)
		}
		fees[j] = v
		current.score += u.copies[j] * v.units
		current.errors += u.copies[j] * v.errors
		if !current.better(best) {
			return best
		}
	}
	for _, j := range u.reps[:u.distinct] {
		if w := u.ones[j]; w == 0 || w == u.m {
			continue
		}
		f := u.dualBound(j, s)
		f = dualMax(f, fees[j])
		current.score += u.copies[j] * (f.units - fees[j].units)
		current.errors += u.copies[j] * (f.errors - fees[j].errors)
		fees[j] = f
		if !current.better(best) {
			return best
		}
	}
	if s.a == 2 {
		return current
	}
	for _, j := range u.reps[:u.distinct] {
		if w := u.ones[j]; w == 0 || w == u.m {
			continue
		}
		// A one-axis feasible point attaining the lower bound settles
		// this column at no flow cost. A zero-error one-axis predictor
		// is also exact (the width-specific argument uses a full row
		// or the first vertical line).
		fit := u.fitBudget(s, j, radixInfinity.units)
		f := radixBill{fit.score, fit.errors}
		if f.less(fees[j]) {
			panic("dual bound exceeds incumbent")
		}
		if f != fees[j] && fit.errors != 0 {
			budget := (best.score-current.score)/u.copies[j] + fees[j].units
			room := radixBill{budget, 3 * u.m}
			var ok bool
			f, _, ok = u.flow.column(u.x, u.m, u.k, j, s.b, u.price, room, nil, nil)
			if !ok {
				u.partialcuts++
				return best
			}
			u.fullcuts++
		}
		current.score += u.copies[j] * (f.units - fees[j].units)
		current.errors += u.copies[j] * (f.errors - fees[j].errors)
		if !current.better(best) {
			return best
		}
	}
	return current
}

// unit=9 incorporates the external tables. unit=1 counts only the
// predictor lengths, since all table space is borrowed from the output.
func (u *dualSearch) solve(limit, unit int) (axisChoice, bool) {
	var best axisChoice
	if unit == 1 {
		best = u.leftRows(limit)
	} else {
		best = u.solveAll(limit, true)
	}
	old := best
	root := 1
	for (root+1)*(root+1) <= u.m {
		root++
	}
	for _, step := range []int{-1, 1} {
		start := root
		if step > 0 {
			start++
		}
		for q := start; q >= 2 && q < u.m; q += step {
			s := shapeForWidth(u.m, q)
			if 4+unit*(s.a+s.b) > best.score {
				break
			}
			best = u.try(best, s, unit)
		}
	}
	return best, best == old
}

func (u *dualSearch) encode(c axisChoice, unit int, mode AxisMode) []byte {
	s := shapeForWidth(u.m, c.q)
	n := c.score - (u.price-3)*c.errors - (unit-1)*(s.a+s.b)
	data := make([]byte, n)
	data[0], data[1], data[2] = byte(mode), byte(s.b), byte(s.b>>8)
	table := make([]digitDelta, s.a+s.b)
	var base cutMask
	signs := make([]int8, len(table))
	for j := range u.k {
		// Decoding happens only for the winner. Packed lists are in
		// ascending column order separately for each sign.
		if u.ones[j] == 0 {
			continue
		}
		if u.ones[j] == u.m {
			base.toggle(j)
			continue
		}
		_, p, ok := u.flow.column(u.x, u.m, u.k, j, s.b, u.price, radixInfinity, signs[:s.a], signs[s.a:])
		if !ok {
			panic("dual winner")
		}
		if p != 0 {
			base.toggle(j)
		}
		for i, v := range signs {
			if v == 1 {
				table[i].plus.toggle(j)
			}
			if v == -1 {
				table[i].minus.toggle(j)
			}
		}
	}
	data[3] = byte(axisLine(base, cutMask{}, data[4:]))
	at := 4 + int(data[3])
	for _, v := range table {
		size := v.put(data[at+1:])
		data[at] = byte(size)
		at += 1 + size
	}
	if c.errors > 0 {
		for t := range u.m {
			h, l := table[t/s.b], table[s.a+t%s.b]
			for j, x := range u.x[t*u.k : (t+1)*u.k] {
				y := int8(base.get(j)+h.plus.get(j)+l.plus.get(j)) - int8(h.minus.get(j)+l.minus.get(j))
				if y < -1 || y > 2 {
					panic("dual prediction")
				}
				d, id := x-y, byte(j)
				if d < 0 {
					d = -d
					id |= 128
				}
				for ; d > 0; d-- {
					data[at], data[at+1], data[at+2] = byte(t), byte(t>>8), id
					at += 3
				}
			}
		}
	}
	if at != n {
		panic("dual price mismatch")
	}
	return data
}

func packDual(x []int8, m, k int, mode AxisMode, unit int, single bool, guard DualGuard) (*RaggedPlan, error) {
	if guard > GuardBoth || m < 1 || m > 65535 || k < 1 || k > 128 || len(x) != m*k || mode < AxisMin || mode > AxisMinGo {
		return nil, ErrShape
	}
	price := 3
	if mode == AxisWork {
		price = 11
	}
	b, d, err := axisInput(x, m, k, price)
	if err != nil {
		return nil, err
	}
	limit := (m + 2048) * ((k + 7) / 8)
	if d >= 0 {
		limit = m * d
	}
	p := &RaggedPlan{m: m, k: k}
	if m >= 3 && limit > 0 {
		u := dualSearch{raggedBuilder: newRagged(b), x: x}
		var c axisChoice
		old := single
		if u.reject(limit, unit, guard) {
			c = axisChoice{score: limit}
		} else if single {
			if unit == 1 {
				c = u.leftRows(limit)
			} else {
				c = u.solveAll(limit, true)
			}
		} else {
			c, old = u.solve(limit, unit)
		}
		if c.q != 0 {
			if old {
				c.score += (9 - unit) * (c.q + (m+c.q-1)/c.q)
				p.data = u.encodeRagged(x, c, mode)
			} else {
				p.data = u.encode(c, unit, mode)
			}
			return p, nil
		}
	}
	if d >= 0 {
		p.direct, err = PackDirect(x, m, k)
	} else {
		p.lut, err = PackBinaryLUT(x, m, k, 8)
	}
	return p, err
}

// PackDual minimizes signed-list bytes plus scratch for all widths,
// or that cost plus eight bytes per unit repair in AxisWork.
func PackDual(x []int8, m, k int, mode AxisMode) (*RaggedPlan, error) {
	return packDual(x, m, k, mode, 9, false, GuardBoth)
}

// PackDualInside uses the same predictor model, charging zero for
// scratch when the tables can occupy the output.
func PackDualInside(x []int8, m, k int, mode AxisMode) (*InsidePlan, error) {
	z, e := packDual(x, m, k, mode, 1, false, GuardBoth)
	if e != nil {
		return nil, e
	}
	return z.Inside(true), nil
}
