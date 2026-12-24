//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/colpair"
	"fmatrix/internal/blockdot"
	"fmatrix/tools/armprobe/wire"
)

// B4P1: each case stores the same four right vectors transposed and
// untransposed. Neither method family pays for a layout conversion.
const panel4Magic = 0x31503442
const panelAlgos = 11

func panel4Cases(h []uint32) bool {
	if h[1] < 32 || h[1] > wire.MaxInput || h[3] > 1 {
		return false
	}
	calibrateBranches()
	pos, limit := uintptr(inputAddr+32), uintptr(inputAddr+h[1])
	for idx := uint32(0); idx < h[2]; idx++ {
		if pos+32 > limit {
			return false
		}
		v := region[uint32](pos, 8)
		m, k := int(v[1]), int(v[2])
		if m < 1 || k < 1 || k > 131071 || m > wire.MaxInput/k || m >= wire.MaxOutput/16 {
			return false
		}
		start := (32 + m*k + 31) &^ 31
		second := (start + 4*k + 31) &^ 31
		expected := (second + 4*k + 31) &^ 31
		bytes := (expected + 16*m + 31) &^ 31
		if int(v[0]) != bytes || pos+uintptr(bytes) > limit {
			return false
		}
		a := region[int8](pos+32, m*k)
		b := region[int8](pos+uintptr(start), 4*k)
		bt := region[int8](pos+uintptr(second), 4*k)
		want := region[int32](pos+uintptr(expected), 4*m)
		for j := range k {
			for c := range 4 {
				if b[4*j+c] != bt[c*k+j] {
					return false
				}
			}
		}
		put(idx + 1)
		if v[3] > 1 {
			return false
		}
		count := panelAlgos + 5*int(v[3])
		for x := range count {
			mode := x
			if h[3] != 0 {
				mode = count - 1 - x
			}
			put(uint32(mode))
			if !panelProduct(a, b, bt, want, mode) {
				return false
			}
		}
		pos += uintptr(bytes)
	}
	return pos == limit
}

type panelJob struct {
	mode, m, k int
	dense      *blockdot.Uniform
	csr        *blockdot.CSR
	near       *blockdot.Near
	shared     *blockdot.Shared
	direct     *blockdot.Direct
	tight      *blockdot.Dense4
	offset     *blockdot.Offset4
	b, bt      []int8
	dst        []int32
	buf        []uint32
}

func (p *panelJob) pack(a []int8) (size, work, records int, err error) {
	code := p.mode
	if code >= 5 {
		code -= 5
	}
	m, k := p.m, p.k
	switch code {
	case 0:
		p.dense, err = blockdot.BindBytes(a, m, k)
		if err == nil {
			size, work = p.dense.Bytes(), p.dense.WorkLen()
		}
	case 1:
		p.csr, err = blockdot.PackCSR(a, m, k)
		if err == nil {
			size, records = p.csr.Bytes(), p.csr.Nonzeros()
		}
	case 2, 3:
		p.near, err = blockdot.PackNear(a, m, k, code-1)
		if err == nil {
			size, work, records = p.near.Bytes(), p.near.WorkLen(), p.near.Records()
		}
	case 4:
		p.shared, err = blockdot.PackShared(a, m, k, colpair.Refine)
		if err == nil {
			size, work, records = p.shared.Bytes(), p.shared.WorkLen(), p.shared.Records()
		}
	case 5:
		p.direct, err = blockdot.PackDirect(a, m, k)
		if err == nil {
			size, records = p.direct.Bytes(), p.direct.Records()
		}
	case 6:
		p.tight, err = blockdot.BindDense4(a, m, k)
		if err == nil {
			size, work = p.tight.Bytes(), p.tight.WorkLen4()
		}
	case 7, 8, 9, 10:
		p.offset, err = blockdot.PackOffset4(a, m, k, blockdot.OffsetKind(code-7))
		if err == nil {
			size, work, records = p.offset.Bytes(), p.offset.WorkLen4(), p.offset.Records()
		}
	default:
		return 0, 0, 0, blockdot.ErrShape
	}
	if p.mode >= 5 && p.mode < panelAlgos {
		work *= 4
	}
	return
}

func (p *panelJob) prepare(t int) error {
	switch p.mode {
	case 0:
		return p.dense.Right(p.bt[t*p.k:(t+1)*p.k], p.buf)
	case 2, 3:
		return p.near.Right(p.bt[t*p.k:(t+1)*p.k], p.buf)
	case 4:
		return p.shared.Right(p.bt[t*p.k:(t+1)*p.k], p.buf)
	case 5:
		return p.dense.Right4(p.b, p.buf)
	case 7, 8:
		return p.near.Right4(p.b, p.buf)
	case 9:
		return p.shared.Right4(p.b, p.buf)
	case 11:
		return p.tight.Right4(p.b, p.buf)
	case 12, 13, 14, 15:
		return p.offset.Right4(p.b, p.buf)
	}
	return nil
}

func (p *panelJob) multiply(t int) error {
	switch p.mode {
	case 0:
		return p.dense.Mul(p.dst[t*p.m:(t+1)*p.m], p.buf)
	case 1:
		return p.csr.Mul(p.dst[t*p.m:(t+1)*p.m], p.bt[t*p.k:(t+1)*p.k])
	case 2, 3:
		return p.near.Mul(p.dst[t*p.m:(t+1)*p.m], p.buf)
	case 4:
		return p.shared.Mul(p.dst[t*p.m:(t+1)*p.m], p.buf)
	case 5:
		return p.dense.Mul4(p.dst, p.buf)
	case 6:
		return p.csr.Mul4(p.dst, p.b)
	case 7, 8:
		return p.near.Mul4(p.dst, p.buf)
	case 9:
		return p.shared.Mul4(p.dst, p.buf)
	case 10:
		return p.direct.Mul4(p.dst, p.b)
	case 11:
		return p.tight.Mul4(p.dst, p.buf)
	case 12, 13, 14, 15:
		return p.offset.Mul4(p.dst, p.buf)
	}
	return blockdot.ErrShape
}

func (p *panelJob) run(n int) error {
	for t := range n {
		if err := p.prepare(t); err != nil {
			return err
		}
		if err := p.multiply(t); err != nil {
			return err
		}
	}
	return nil
}

func panelProduct(a, b, bt []int8, want []int32, mode int) bool {
	reset()
	p := panelJob{mode: mode, m: len(want) / 4, k: len(b) / 4, b: b, bt: bt}
	start()
	size, work, records, err := p.pack(a)
	end()
	if err != nil || work < 0 || work >= wire.MaxWork/4 {
		return false
	}
	put(uint32(size))
	put(uint32(work * 4))
	put(uint32(records))
	put(allocated())
	full := region[int32](outputAddr, len(want)+1)
	raw := region[uint32](workAddr, work+1)
	p.buf, p.dst = raw[:work:work], full[:len(want):len(want)]
	n := 1
	if mode < 5 {
		n = 4
	}
	before := allocated()
	for trial := range 2 {
		for i := range full {
			full[i] = 0x5aa55aa5
		}
		for i := range raw {
			raw[i] = 0xa5a5a5a5
		}
		if trial == 0 {
			start()
			err = p.run(n)
			end()
		} else {
			for t := range n {
				start()
				err = p.prepare(t)
				end()
				if err != nil {
					return false
				}
				start()
				err = p.multiply(t)
				end()
				if err != nil {
					return false
				}
			}
		}
		if err != nil || full[len(want)] != 0x5aa55aa5 || raw[work] != 0xa5a5a5a5 || allocated() != before {
			return false
		}
		for i, v := range want {
			at := i
			if mode < 5 {
				at = (i%4)*p.m + i/4
			}
			if p.dst[at] != v {
				put(uint32(i + 1))
				put(uint32(p.dst[at]))
				put(uint32(v))
				return false
			}
		}
	}
	put(0)
	return true
}
