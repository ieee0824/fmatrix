//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/cyclic"
	"fmatrix/internal/intproduct"
	"fmatrix/tools/armprobe/wire"
)

const (
	periodicDense = iota
	periodicRLE
	periodicPairs
	periodicOrdered
	periodicSweep
	periodicWalk
	periodicChoose
	periodicZero
	periodicOriginal
	periodicMethods
	periodicMagic = 0x31445250 // PRD1
)

type periodicJob struct {
	m, k, n int
	a, bt   []int32
	x, y    []cyclic.Pattern
	want    []int64
}

// Packet inputs contain contiguous rows and transposed columns when
// either conventional control is requested, then the run descriptors.
// Scratch uses the first half of work. The second holds slice headers.
func periodicRead(base uintptr, h []uint32) (periodicJob, bool) {
	m, k, n := int(h[1]), int(h[2]), int(h[3])
	p := periodicJob{m: m, k: k, n: n}
	if m <= 0 || k <= 0 || n <= 0 || m > 65536 || n > 65536 || m > (wire.MaxOutput/8-1)/n ||
		h[4] == 0 || h[4]>>periodicMethods != 0 || h[5] > 1<<18 {
		return p, false
	}
	stop := base + uintptr(h[0])
	pos := base + 32
	if h[4]&3 != 0 {
		if k > (4<<20)/(m+n) || pos+uintptr(4*(m+n)*k) > stop {
			return p, false
		}
		p.a = region[int32](pos, m*k)
		pos += uintptr(4 * m * k)
		p.bt = region[int32](pos, n*k)
		pos += uintptr(4 * n * k)
	}
	patterns := region[cyclic.Pattern](workAddr+wire.MaxWork/2, m+n)
	count := uint32(0)
	for i := range patterns {
		if pos+16 > stop {
			return p, false
		}
		q := region[uint32](pos, 4)
		pos += 16
		if q[2] == 0 || q[2] > h[5]-count || pos+8*uintptr(q[2]) > stop {
			return p, false
		}
		count += q[2]
		patterns[i] = cyclic.Pattern{Step: int32(q[0]), Offset: int32(q[1]), Runs: region[cyclic.Run](pos, int(q[2]))}
		pos += 8 * uintptr(q[2])
	}
	if count != h[5] || pos+uintptr(8*m*n) != stop {
		return p, false
	}
	p.x, p.y = patterns[:m:m], patterns[m:]
	p.want = region[int64](pos, m*n)
	return p, true
}

func (j *periodicJob) run(id int, dst []int64) bool {
	var a, b *cyclic.RunFamily
	var left, right intproduct.Intervals
	var p cyclic.RunPlan
	var err error
	var retained uint32
	var work []cyclic.RunEvent
	switch id {
	case periodicDense:
		retained = uint32((len(j.a) + len(j.bt)) * 4)
	case periodicRLE:
		start()
		left = intproduct.PackIntervals(j.a, j.k)
		right = intproduct.PackIntervals(j.bt, j.k)
		end()
		u, r := left.Counts()
		v, s := right.Counts()
		retained = uint32(8*(u+v) + 4*(r+s))
	default:
		start()
		a, err = cyclic.NewRunLeft(j.k, j.x)
		if err == nil {
			b, err = cyclic.NewRunRight(j.k, j.y)
		}
		if err == nil {
			p, err = cyclic.PrepareRuns(a, b)
		}
		end()
		if err != nil {
			return false
		}
		retained = uint32(a.Bytes() + b.Bytes())
		if id == periodicSweep || id == periodicChoose {
			if p.WorkLen() > wire.MaxWork/32-1 {
				return false
			}
			work = region[cyclic.RunEvent](workAddr, p.WorkLen()+1)
			work[len(work)-1] = cyclic.RunEvent{}
			work = work[:len(work)-1]
		}
	}
	before := allocated()
	put(retained)
	put(before)
	put(uint32(len(work) * 16))
	switch id {
	case periodicDense:
		start()
		intproduct.DotRows(dst, j.a, j.bt, j.m, j.k, j.n)
		end()
	case periodicRLE:
		start()
		intproduct.MergeRows(dst, left, right)
		end()
	case periodicPairs:
		start()
		err = p.MulRectangles(dst)
		end()
	case periodicOrdered:
		start()
		err = p.Mul(dst)
		end()
	case periodicSweep:
		start()
		err = p.MulSweep(dst, work[:len(work):len(work)])
		end()
	case periodicWalk:
		start()
		err = p.MulWalk(dst)
		end()
	case periodicChoose, periodicZero:
		start()
		err = p.MulAuto(dst, work[:len(work):len(work)])
		end()
	case periodicOriginal:
		start()
		err = p.MulOriginalZero(dst)
		end()
	}
	if work != nil && work[:cap(work)][len(work)] != (cyclic.RunEvent{}) {
		return false
	}
	if err != nil || before != allocated() {
		return false
	}
	for i, x := range j.want {
		if x != dst[i] {
			return false
		}
	}
	return true
}

func periodicCases(header []uint32) bool {
	if header[1] < 32 || header[1] > wire.MaxInput || header[3] > 1 {
		return false
	}
	calibrateBranches()
	pos, stop := uintptr(inputAddr+32), uintptr(inputAddr+header[1])
	for i := uint32(1); i <= header[2]; i++ {
		if pos+32 > stop {
			return false
		}
		h := region[uint32](pos, 8)
		if h[0] < 32 || h[0] > wire.MaxInput || pos+uintptr(h[0]) > stop {
			return false
		}
		j, ok := periodicRead(pos, h)
		if !ok {
			return false
		}
		put(i)
		dst := region[int64](outputAddr, j.m*j.n+1)
		last := len(dst) - 1
		for ix := range periodicMethods {
			id := ix
			if header[3] != 0 {
				id = periodicMethods - 1 - ix
			}
			if h[4]&(1<<id) == 0 {
				continue
			}
			put(uint32(id + 1))
			reset()
			for k, x := range j.want {
				dst[k] = ^x
			}
			dst[last] = 0x3cade
			if !j.run(id, dst[:last:last]) || dst[last] != 0x3cade {
				return false
			}
		}
		pos += uintptr(h[0])
	}
	return pos == stop
}
