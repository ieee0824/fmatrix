//go:build arm && armprobe && !columns && factorprobe

package main

import "fmatrix/factorgrid"

const hasFactorCases = true

type factorProgram interface {
	WorkLen() int
	RetainedBytes() uint64
	Stats() factorgrid.Stats
	TransposeStats() factorgrid.Stats
	Mul([]int64, []int64, int, []int64) error
	MulTranspose([]int64, []int64, int, []int64) error
}

// The header and all int64 slices are provided by the paired host
// driver. No SD, networking or physical device is involved.
func factorCases(h []uint32) bool {
	m, n, w := int(h[1]), int(h[2]), int(h[3]&255)
	modes := int(h[3] >> 8)
	limit := 10
	if layerModes != 0 {
		limit = layerModes
	}
	if m < 1 || m > 2048 || n < 1 || n > 2048 || w < 1 || w > 4 || modes < 1 || modes >= 1<<limit {
		return false
	}
	data := region[int64](inputAddr+16, m*n+(n+m)*w)
	a, x, z := data[:m*n], data[m*n:m*n+n*w], data[m*n+n*w:]
	for id := 0; id < limit; id++ {
		if modes&(1<<id) == 0 {
			continue
		}
		reset()
		var p factorProgram
		var err error
		start()
		if layerModes != 0 {
			p, err = compileLayer(id, a, m, n, w)
		} else {
			switch id {
			case 0:
				p, err = factorgrid.Compile(a, m, n)
			case 1:
				p, err = factorgrid.CompileShared(a, m, n)
			case 2:
				p, err = factorgrid.CompilePlanned(a, m, n, factorgrid.StorageFirst)
			case 3:
				p, err = factorgrid.CompileExtra(a, m, n, factorgrid.StorageFirst, max(m, n))
			case 7:
				p, err = factorgrid.CompileReweighted(a, m, n)
			case 8:
				p, err = factorgrid.CompileJoint(a, m, n, factorgrid.StorageFirst, 0)
			case 9:
				p, err = factorgrid.CompileJoint(a, m, n, factorgrid.StorageFirst, max(m, n))
			default:
				p, err = factorgrid.CompileParity(a, m, n, factorgrid.ParityMethod(id-4))
			}
		}
		end()
		if err != nil || p.WorkLen() < 1 || p.WorkLen() > 1<<19 || p.RetainedBytes() >= 1<<26 {
			return false
		}
		put(uint32(id))
		put(allocated())
		put(uint32(p.RetainedBytes()))
		put(uint32(p.WorkLen()))
		work := region[int64](workAddr, p.WorkLen())
		for dir := range 2 {
			s := p.Stats()
			y := region[int64](outputAddr, m*w)
			if dir != 0 {
				s = p.TransposeStats()
				y = region[int64](outputAddr, n*w)
			}
			put(uint32(s.Multiplies))
			put(uint32(s.Additions))
			put(uint32(s.Factors))
			put(uint32(s.Coefficients))
			put(uint32(s.IndexBytes))
			for i := range y {
				y[i] = -3329
			}
			for i := range work {
				work[i] = -8731
			}
			before := allocated()
			if dir == 0 {
				start()
				err = p.Mul(y, x, w, work)
				end()
			} else {
				start()
				err = p.MulTranspose(y, z, w, work)
				end()
			}
			if err != nil || allocated() != before {
				return false
			}
			for _, v := range y {
				put(uint32(v))
				put(uint32(uint64(v) >> 32))
			}
		}
	}
	return true
}
