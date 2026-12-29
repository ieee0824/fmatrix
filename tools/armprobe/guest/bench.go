//go:build arm && armprobe && !columns

package main

import (
	"unsafe"

	"fmatrix/corner"
	"fmatrix/internal/intproduct"
	"fmatrix/tools/armprobe/wire"
)

type job struct {
	held                *fixedLeft
	m, k, n             int
	a, b                *corner.Matrix
	x, y, before, after []int32
	want                []int64
}

func load(base uintptr, h []uint32, dense bool) (job, bool) {
	m, k, n := int(h[1]), int(h[2]), int(h[3])
	za, zb := int(h[4]), int(h[5])
	j := job{m: m, k: k, n: n}
	if m <= 0 || n <= 0 || k <= 0 || za < 0 || zb < 0 || h[7]&wire.NoOutput == 0 && m > (wire.MaxOutput/8-1)/n {
		return j, false
	}
	pos := base + 32
	for side := 0; side < 2; side++ {
		r, c, z := m, k, za
		if side != 0 {
			r, c, z = k, n, zb
		}
		var a *corner.Matrix
		var err error
		before := allocated()
		if dense {
			if r > wire.MaxInput/4/c {
				return j, false
			}
			src := region[int32](pos, r*c)
			if side == 0 {
				j.x = src
			} else {
				j.y = src
			}
			start()
			a, err = corner.Pack(src, r, c)
			end()
			pos += uintptr(4 * r * c)
		} else {
			if z > wire.MaxInput/16 {
				return j, false
			}
			src := region[corner.Entry](pos, z)
			start()
			a, err = corner.New(r, c, src)
			end()
			pos += uintptr(16 * z)
		}
		if err != nil || a.Count() != z {
			return j, false
		}
		if side == 0 {
			j.a = a
		} else {
			j.b = a
		}
		put(uint32(wire.ReadA + side))
		put(uint32(a.Bytes()))
		put(allocated() - before)
	}
	if h[7]&wire.TimeGaps != 0 {
		j.before = region[int32](pos, m)
		pos += uintptr(4 * m)
		j.after = region[int32](pos, n)
		pos += uintptr(4 * n)
	}
	if h[7]&wire.NoOutput != 0 {
		return j, pos == base+uintptr(h[0])
	}
	if pos+uintptr(8*m*n) != base+uintptr(h[0]) {
		return j, false
	}
	j.want = region[int64](pos, m*n)
	return j, true
}

type metrics struct {
	retained, work, arena uint32
	side, space           [2]uint32
	rank                  uint64
	scale                 corner.ScaleInfo
}

// All methods start at the same arena address for given A and B.
// Output, work, packet processing and validation are outside allocation
// and instruction counting. The reads/writes inside Mul are counted.
func (j *job) execute(which int, dst []int64) (metrics, bool) {
	m, k, n := j.m, j.k, j.n
	a, b := j.a, j.b
	var degree *corner.Plan
	var span *corner.SpanPlan
	var sw *corner.SwitchPlan
	var point *corner.PointPlan
	var pos *corner.PositionPlan
	var stars *corner.StarPlan
	var overlap *corner.OverlapPlan
	var word *corner.WordSwitchPlan
	var scaled *corner.ScaledSwitchPlan
	var stream corner.StreamPlan
	var entries []corner.Entry
	var bt []int32
	var err error
	var mem metrics
	lo := allocated()
	switch which {
	case wire.Panel24, wire.Panel48, wire.Panel96, wire.Panel192, wire.Visit48:
		return j.panel(which, dst)
	case wire.Degree:
		start()
		degree, err = corner.Prepare(a, b)
		end()
	case wire.Rows:
		start()
		degree, err = corner.PrepareRows(a, b)
		end()
	case wire.Span:
		start()
		span, err = corner.PrepareSpans(a, b)
		end()
	case wire.Switch:
		start()
		sw, err = corner.PrepareSwitches(a, b)
		end()
	case wire.Point:
		start()
		point, err = corner.PreparePoints(a, b)
		end()
	case wire.Unit:
		start()
		point, err = corner.PrepareUnitSteps(j.before, j.after, k)
		end()
	case wire.Position:
		if j.held != nil {
			start()
			pos, err = j.held.pos.With(b)
			end()
		} else {
			start()
			pos, err = corner.PreparePositions(a, b)
			end()
		}
	case wire.Stars:
		start()
		stars, err = corner.PrepareStars(a, b)
		end()
	case wire.Overlap:
		if j.held != nil {
			start()
			overlap, err = j.held.intervals.With(b)
			end()
		} else {
			start()
			overlap, err = corner.PrepareOverlaps(a, b)
			end()
		}
	case wire.Word, wire.WordAdd, wire.WordRun, wire.WordLift:
		start()
		word, err = corner.PrepareWordSwitches(a, b)
		end()
	case wire.Scaled, wire.ScaledGo, wire.ScaledRuns:
		start()
		scaled, err = corner.PrepareScaledSwitches(a, b)
		end()
	case wire.Unpacked:
		start()
		scaled, err = corner.PrepareUnpackedSwitches(a, b)
		end()
	case wire.Stream:
		var left *corner.Stream
		if j.held != nil {
			left = j.held.stream
		} else {
			start()
			left, err = corner.PrepareLeftStream(a)
			end()
			if err != nil {
				return mem, false
			}
		}
		mem.side[0], mem.space[0] = uint32(left.Bytes()), allocated()-lo
		lo = allocated()
		start()
		right, e := corner.PrepareRightStream(b)
		end()
		if e != nil {
			return mem, false
		}
		mem.side[1], mem.space[1] = uint32(right.Bytes()), allocated()-lo
		lo = allocated()
		start()
		stream, err = corner.JoinStreams(left, right)
		end()
	case wire.Right, wire.Table:
		if j.x == nil || k > wire.MaxWork/8 || which == wire.Table && j.held == nil {
			return mem, false
		}
		start()
		entries = b.Entries(nil)
		end()
	case wire.Left:
		if j.y == nil || k > wire.MaxWork/8-m {
			return mem, false
		}
		if j.held != nil {
			entries = j.held.entries
			start()
		} else {
			start()
			entries = a.Entries(nil)
		}
		bt = make([]int32, len(j.y))
		for t := range k {
			for v := range n {
				bt[v*k+t] = j.y[t*n+v]
			}
		}
		end()
	case wire.Dense, wire.Gap, wire.GapRows:
		start()
		end()
	default:
		return mem, false
	}
	if err != nil {
		return mem, false
	}
	mem.arena = allocated() - lo
	switch which {
	case wire.Degree, wire.Rows:
		mem.retained = uint32(degree.Bytes())
	case wire.Span:
		mem.retained, mem.work = uint32(span.Bytes()), uint32(span.WorkLen()*8)
	case wire.Switch:
		mem.retained, mem.work = uint32(sw.Bytes()), uint32(sw.WorkBytes())
	case wire.Point, wire.Unit:
		mem.retained = uint32(point.Bytes())
	case wire.Position:
		mem.retained, mem.work = uint32(pos.Bytes()), uint32(pos.WorkLen()*8)
	case wire.Stars:
		mem.retained, mem.work = uint32(stars.Bytes()), uint32(stars.WorkBytes())
	case wire.Overlap:
		mem.retained = uint32(overlap.Bytes())
	case wire.Word, wire.WordAdd, wire.WordRun, wire.WordLift:
		mem.retained, mem.work = uint32(word.Bytes()), uint32(word.WorkBytes())
	case wire.Stream:
		mem.retained, mem.work = uint32(stream.Bytes()), uint32(stream.WorkBytes())
		if mem.arena != 0 || mem.retained != mem.side[0]+mem.side[1] {
			return mem, false
		}
	case wire.Scaled, wire.ScaledGo, wire.Unpacked, wire.ScaledRuns:
		mem.retained, mem.work = uint32(scaled.Bytes()), uint32(scaled.WorkBytes())
		mem.scale = scaled.Info()
	case wire.Dense:
		mem.retained = uint32(4 * (len(j.x) + len(j.y)))
	case wire.Right:
		mem.retained, mem.work = uint32(4*len(j.x)+16*cap(entries)), uint32(8*k)
	case wire.Table:
		mem.retained = uint32(8*cap(j.held.table) + 16*cap(entries))
	case wire.Left:
		mem.retained, mem.work = uint32(4*cap(bt)+16*cap(entries)), uint32(8*(k+m))
	case wire.Gap, wire.GapRows:
		mem.retained = uint32(4 * (m + n))
	}
	if mem.work > wire.MaxWork {
		return mem, false
	}
	buf := region[uint32](workAddr, int(mem.work/4)+1)
	for i := range buf {
		buf[i] = 0xa5a5a5a5
	}
	work := region[int64](workAddr, int(mem.work/8))
	before := allocated()
	switch which {
	case wire.Degree, wire.Rows:
		start()
		err = degree.Mul(dst)
		end()
	case wire.Span:
		start()
		err = span.Mul(dst, work)
		end()
	case wire.Switch:
		slots := region[corner.SwitchSlot](workAddr, sw.WorkLen())
		start()
		err = sw.Mul(dst, slots)
		end()
	case wire.Point, wire.Unit:
		start()
		err = point.Mul(dst)
		end()
	case wire.Position:
		start()
		err = pos.Mul(dst, work)
		end()
	case wire.Stars:
		slots := region[corner.StarSlot](workAddr, stars.WorkLen())
		start()
		mem.rank, err = stars.MulWithRank(dst, slots)
		end()
	case wire.Overlap:
		start()
		err = overlap.Mul(dst)
		end()
	case wire.Word, wire.WordAdd, wire.WordRun, wire.WordLift:
		slots := region[corner.WordSlot](workAddr, word.WorkLen())
		switch which {
		case wire.Word:
			start()
			err = word.MulSubtract(dst, slots)
			end()
		case wire.WordAdd:
			start()
			err = word.MulAccumulate(dst, slots)
			end()
		case wire.WordRun:
			start()
			err = word.MulRuns(dst, slots)
			end()
		case wire.WordLift:
			start()
			err = word.Mul(dst, slots)
			end()
		}
	case wire.Stream:
		slots := region[corner.WordSlot](workAddr, stream.WorkLen())
		start()
		err = stream.Mul(dst, slots)
		end()
	case wire.Scaled, wire.ScaledGo, wire.Unpacked, wire.ScaledRuns:
		slots := region[corner.ScaledSlot](workAddr, scaled.WorkLen())
		if which == wire.ScaledGo {
			start()
			err = scaled.MulGo(dst, slots)
			end()
		} else if which == wire.ScaledRuns {
			start()
			err = scaled.MulRuns(dst, slots)
			end()
		} else {
			start()
			err = scaled.Mul(dst, slots)
			end()
		}
	case wire.Dense:
		start()
		intproduct.Triple(dst, j.x, j.y, m, k, n)
		end()
	case wire.Right:
		start()
		intproduct.OneRight(dst, j.x, entries, work, k, n)
		end()
	case wire.Table:
		start()
		intproduct.FromSuffixes(dst, j.held.table, entries, k, n)
		end()
	case wire.Left:
		start()
		intproduct.OneLeft(dst, entries, bt, work, m, k, n)
		end()
	case wire.Gap:
		start()
		intproduct.Gaps(dst, j.before, j.after, k)
		end()
	case wire.GapRows:
		start()
		intproduct.GapRows(dst, j.before, j.after, k)
		end()
	}
	return mem, err == nil && allocated() == before && buf[len(buf)-1] == 0xa5a5a5a5
}

func calibrateBranches()

func cases() bool {
	header := region[uint32](inputAddr, 4)
	if header[0] == 0 {
		return true
	} // calibration only
	if hasFactorCases && header[0] == 0x31474641 {
		return factorCases(header)
	}
	if header[0] == boundMagic {
		return boundCases(header)
	}
	if header[0] == orderMagic {
		return orderCases(header)
	}
	if header[0] == cycleMagic {
		return cycleCases(header)
	}
	if header[0] == periodicMagic {
		return periodicCases(header)
	}
	if header[0] == profileMagic {
		return profileCases(header)
	}
	if header[0] == panel4Magic {
		return panel4Cases(header)
	}
	if header[0] == productMagic {
		return products(header)
	}
	if header[0] == layoutMagic || header[0] == indexedMagic {
		return layoutCases(header)
	}
	if header[0] == 0x31444243 {
		calibrateBranches()
		return true
	}
	if header[0] != wire.Magic || header[1] > wire.MaxInput || header[3] > 13 {
		return false
	}
	if header[3] == 10 || header[3] == 11 {
		return large(header)
	}
	if header[3] == 9 {
		return false
	}
	if header[3] == 8 {
		return calibratedExclusion()
	}
	if header[3] == 6 || header[3] == 7 {
		return repeat(header)
	}
	pos := uintptr(inputAddr + 16)
	limit := uintptr(inputAddr + header[1])
	for id := uint32(0); id < header[2]; id++ {
		if pos+32 > limit {
			return false
		}
		h := region[uint32](pos, 8)
		if h[0] < 32 || h[0] > wire.MaxInput || pos+uintptr(h[0]) > limit || h[6] == 0 || h[6]>>wire.Methods != 0 {
			return false
		}
		if h[7]&wire.NoOutput != 0 && header[3]&4 == 0 {
			return false
		}
		reset()
		put(id + 1)
		j, ok := load(pos, h, h[7]&wire.DenseInput != 0)
		if !ok {
			return false
		}
		if header[3] >= 12 {
			if !j.inspectWindows(header[3]&1 != 0) {
				return false
			}
			pos += uintptr(h[0])
			continue
		}
		if header[3]&4 != 0 {
			if !j.inspectRank(header[3]&1 != 0) {
				return false
			}
			pos += uintptr(h[0])
			continue
		}
		if header[3]&2 != 0 {
			if !j.inspect(h[6], header[3]&1 != 0) {
				return false
			}
			pos += uintptr(h[0])
			continue
		}
		dst := region[int64](outputAddr, len(j.want)+1)
		last := len(j.want)
		top := allocated()
		for ix := range wire.Methods {
			which := ix
			if header[3] != 0 {
				which = wire.Methods - ix - 1
			}
			if h[6]&(1<<which) == 0 {
				continue
			}
			*(*uint32)(unsafe.Pointer(uintptr(cursor))) = arena + top
			for i := range dst {
				dst[i] = 0x051a051a051a051a
			}
			put(uint32(which + 1))
			mem, ok := j.execute(which, dst[:last:last])
			bad := uint32(0)
			if !ok || dst[last] != 0x051a051a051a051a {
				bad = 0xffffffff
			}
			for i, x := range j.want {
				if dst[i] != x {
					if bad == 0 {
						bad = uint32(i + 1)
					}
					break
				}
			}
			put(mem.retained)
			put(mem.work)
			put(mem.arena)
			put(bad)
			if which == wire.Stream {
				for side := range 2 {
					put(mem.side[side])
					put(mem.space[side])
				}
			}
			if which == wire.Stars {
				put(uint32(mem.rank))
				put(uint32(mem.rank >> 32))
			}
			if which == wire.Scaled || which == wire.ScaledGo || which == wire.Unpacked || which == wire.ScaledRuns {
				put(uint32(mem.scale.TimeShift))
				put(uint32(mem.scale.Shear))
				put(uint32(mem.scale.ResidueBits))
				if mem.scale.Packed {
					put(1)
				} else {
					put(0)
				}
				put(uint32(mem.scale.Changes))
			}
			if bad != 0 {
				return false
			}
		}
		pos += uintptr(h[0])
	}
	return pos == limit
}
