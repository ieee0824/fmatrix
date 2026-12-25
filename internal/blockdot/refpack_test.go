//go:build armprobe || chainbench

package blockdot

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func TestRefPackOverhead(t *testing.T) {
	extra := unsafe.Sizeof(RefPack4{}) - unsafe.Sizeof(Factors4{})
	limit := uintptr(24)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		limit = 40
	}
	if extra > limit || unsafe.Sizeof(refDecision{}) > 4 {
		t.Fatal("planner overhead", extra, unsafe.Sizeof(refDecision{}))
	}
	t.Log("additional plan bytes", extra)
}

func refExample(rows [][]uint16, classes int) *Factors4 {
	q := &Factors4{m: len(rows), degree: len(rows[0]), parts: &Octets4{p: &Patch4{Slice4: Slice4{m: classes}}}}
	for _, row := range rows {
		if len(row) != q.degree {
			q.degree = -1
		}
		q.ids = append(q.ids, row...)
	}
	if q.degree < 0 {
		for n := 0; len(q.ends) < q.m; {
			n += len(rows[len(q.ends)])
			q.ends = append(q.ends, uint32(n))
		}
	}
	return q
}

// This oracle works on sets, enumerates all span ends explicitly and
// constructs the common base by intersection. No transition cache.
func refOracle(masks []uint16, levels []uint16, wide bool) refCost {
	w := 1
	if wide {
		w = 2
	}
	m := len(masks)
	cost := make([]refCost, m+1)
	for i := m - 1; i >= 0; i-- {
		previous := uint16(0)
		if i != 0 {
			previous = masks[i-1]
		}
		mask := masks[i]
		n := bits.OnesCount16(mask)
		size := 1 + n*w
		if w == 2 && n >= 2 {
			ok, last := true, -1
			for j, u := range levels {
				if mask>>j&1 == 0 {
					continue
				}
				if last >= 0 && int(u) > last+256 {
					ok = false
				}
				last = int(u)
			}
			if ok {
				size = n + 2
			}
		}
		best := cost[i+1].plus(refCost{size, n, max(n-1, 0)})
		consider := func(end, size, reads, adds int) {
			try := cost[end].plus(refCost{size, reads, adds})
			if try.better(best) {
				best = try
			}
		}
		delta := bits.OnesCount16(mask ^ previous)
		if delta <= max(0, n-1) {
			consider(i+1, 2+w*delta, delta, delta)
		}
		for end := i + 1; end <= m; end++ {
			length := end - i
			base := mask
			repeat, constant := true, true
			for _, cur := range masks[i:end] {
				base &= cur
				repeat = repeat && cur == previous
				constant = constant && bits.OnesCount16(cur) == n
			}
			if repeat {
				consider(end, 3, 0, 0)
			}
			if length < 2 {
				continue
			}
			if constant && bits.OnesCount16(base) == n-1 {
				ok := true
				first, step := 0, 0
				for j, cur := range masks[i:end] {
					u := int(levels[bits.TrailingZeros16(cur&^base)])
					switch j {
					case 0:
						first = u
					case 1:
						step = u - first
					}
					if first+j*step != u {
						ok = false
					}
				}
				if ok && step != 0 {
					adds := 0
					if n > 1 {
						adds = n - 2 + length
					}
					consider(end, 3+w*(n+1), n-1+length, adds)
				}
			}
			old := previous
			rising, falling := true, true
			first, step, adds := 0, 0, 0
			for j, cur := range masks[i:end] {
				if bits.OnesCount16(cur^old) != 1 {
					rising, falling = false, false
					break
				}
				rising = rising && cur&old == old
				falling = falling && cur&old == cur && bits.OnesCount16(cur) >= 2
				u := int(levels[bits.TrailingZeros16(cur^old)])
				switch j {
				case 0:
					first = u
				case 1:
					step = u - first
				}
				if first+j*step != u {
					rising, falling = false, false
					break
				}
				if old != 0 {
					adds++
				}
				old = cur
			}
			if rising || falling {
				consider(end, 3+2*w, length, adds)
			}
		}
		cost[i] = best
	}
	return cost[0]
}

func verifyRefRows(t *testing.T, rows [][]uint16, c int) *RefPack4 {
	t.Helper()
	q := refExample(rows, c)
	p := q.PackReferences()
	partial := make([]int32, 4*c)
	for j := range partial {
		partial[j] = int32(uint32(j)*2654435761 + 0x80000000)
	}
	got := make([]int32, len(rows)*4)
	directAdds := 0
	for i, row := range rows {
		directAdds += max(0, len(row)-1)
		for j := range 4 {
			got[4*i+j] = 0x52d37f67
		}
	}
	p.restore(got, partial)
	for i, row := range rows {
		for j := range 4 {
			z := int64(0)
			for _, id := range row {
				z += int64(partial[4*int(id)+j])
			}
			if got[4*i+j] != int32(z) {
				t.Fatal("wrong sum at", i, j, got[4*i+j], int32(z))
			}
		}
	}
	if p.Bytes() > q.Bytes() || p.WorkLen4() != q.WorkLen4() ||
		p.VectorAdds() > directAdds || p.PartialReads() > len(q.ids) ||
		(p.program != nil && (p.left.ids != nil || p.left.ends != nil)) ||
		len(p.program) != cap(p.program) {
		t.Fatal("resource limit", p.Bytes(), q.Bytes(), p.reads, p.adds)
	}
	return p
}

func verifyRefOracle(t *testing.T, masks, levels []uint16, c int) {
	rows := make([][]uint16, len(masks))
	for i, mask := range masks {
		for j, u := range levels {
			if mask>>j&1 != 0 {
				rows[i] = append(rows[i], u)
			}
		}
	}
	q := refExample(rows, c)
	decisions := make([]refDecision, len(masks))
	w := 1
	if c > 256 {
		w = 2
	}
	got, raw := refPlan(q, w, decisions)
	want := refOracle(masks, levels, w > 1)
	if got != want {
		t.Fatal("plan", masks, levels, got, want)
	}
	if w == 1 && q.ends == nil {
		raw.size = len(q.ids)
	}
	if raw.better(want) {
		want = raw
	}
	p := verifyRefRows(t, rows, c)
	if (refCost{p.ReferenceBytes(), p.PartialReads(), p.VectorAdds()}) != want {
		t.Fatal("fallback", masks, want, p)
	}
}

func TestRefPackOptimum(t *testing.T) {
	for n := range 1 << 15 {
		masks := [5]uint16{}
		for i := range masks {
			masks[i] = uint16((n >> (3 * i)) & 7)
		}
		verifyRefOracle(t, masks[:], []uint16{0, 1, 2}, 3)
	}
	rng := rand.New(rand.NewPCG(21, 213))
	levels := []uint16{0, 1, 2, 7, 13, 257, 513, 770, 771, 772, 773}
	for range 2048 {
		masks := make([]uint16, 1+rng.IntN(13))
		for i := range masks {
			if i == 0 || rng.IntN(4) == 0 {
				masks[i] = uint16(rng.Uint32() & 2047)
			} else {
				masks[i] = masks[i-1]
				if rng.IntN(3) > 0 {
					masks[i] ^= 1 << rng.IntN(11)
				}
			}
		}
		verifyRefOracle(t, masks, levels, 774)
	}
}

func TestRefPackPatterns(t *testing.T) {
	grow, shrink, strip := make([][]uint16, 128), make([][]uint16, 128), make([][]uint16, 128)
	full := make([]uint16, 128)
	for j := range full {
		full[j] = uint16(j)
	}
	for i := range grow {
		grow[i] = full[:i+1]
		shrink[i] = full[:128-i]
		strip[i] = []uint16{0, uint16(i + 1)}
	}
	p := verifyRefRows(t, grow, 128)
	if p.ReferenceBytes() != 5 || p.PartialReads() != 128 || p.VectorAdds() != 127 {
		t.Fatal("growing sequence", p)
	}
	p = verifyRefRows(t, strip, 129)
	if p.ReferenceBytes() != 6 || p.PartialReads() != 129 || p.VectorAdds() != 128 {
		t.Fatal("shared terms", p)
	}
	slices.Reverse(strip)
	verifyRefRows(t, strip, 129)
	verifyRefRows(t, shrink, 128)
	verifyRefRows(t, [][]uint16{nil, nil, {}, nil}, 0)
	verifyRefRows(t, [][]uint16{{1, 2, 27, 99, 123, 456, 999}, {0, 2, 27, 99, 123, 456, 998}, nil, nil, {0}, {0}}, 1000)
	verifyRefRows(t, [][]uint16{{0, 1, 255}, {1, 3, 4}, {4, 7, 77}}, 256)
	verifyRefRows(t, [][]uint16{{0, 1, 256}, {1, 3, 4}, {4, 7, 77}}, 257)
}

func TestRefPackLimits(t *testing.T) {
	const limit = 65536
	all := make([]uint16, limit)
	rows := make([][]uint16, limit)
	for i := range all {
		all[i] = uint16(i)
		rows[i] = all[i : i+1]
	}
	p := verifyRefRows(t, rows, limit)
	if p.ReferenceBytes() != 7 || p.reads != limit || p.adds != 0 {
		t.Fatal(p)
	}
	slices.Reverse(rows)
	verifyRefRows(t, rows, limit)
	verifyRefRows(t, [][]uint16{nil, all, all, all[1:], nil, all[:31], all[:30]}, limit)
	for i := range rows {
		rows[i] = all[limit-3:]
	}
	verifyRefRows(t, rows, limit)
	verifyRefRows(t, [][]uint16{{0, 65535}, {0, 5000}, {0, 4000}, {0, 3000}, {0, 2000}, {0, 1000}}, limit)
}

func TestRefPackLongEdits(t *testing.T) {
	if (*Factors4)(nil).PackReferences() != nil || (&Factors4{}).PackReferences() != nil {
		t.Fatal("accepted invalid factorization")
	}
	// Make the 31-value count escape compulsory on both halves of one
	// edit. Large gaps prevent the literal gap format from winning.
	var a, b []uint16
	for i := range 200 {
		if i < 160 {
			a = append(a, uint16(i*300))
		}
		if i >= 40 {
			b = append(b, uint16(i*300))
		}
	}
	p := verifyRefRows(t, [][]uint16{a, b}, 65536)
	if p.ReferenceBytes() != 3+2*160+6+2*80 || p.PartialReads() != 240 ||
		p.VectorAdds() != 239 || p.program[3+2*160]&7 != refEdit {
		t.Fatal("long escaped edit", p.ReferenceBytes(), p.PartialReads(), p.VectorAdds())
	}
}
