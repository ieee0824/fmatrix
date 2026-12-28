//go:build arm.6 && armprobe && onecolprobe && tritprobe && fiveprobe && !purego

package method4

import (
	"unsafe"

	"fmatrix/internal/indexpanel"
	"fmatrix/internal/tritdenseone"
	"fmatrix/internal/tritfew"
	"fmatrix/internal/tritone"
)

var OnecolNames = [...]string{"dense", "raw", "one", "few", "fewopt", "pick", "sample", "padraw", "padfive", "batchraw", "batchfive"}

// The existing PMM1 frame carries four contiguous independent vectors
// and four contiguous answers. A timed call charges four single-vector
// calls, unless this is an explicitly labeled simultaneous control.
type onecol struct {
	tritfew.Reader
	m int
}

func (p *onecol) WorkLen4() int { return p.WorkLen1() }
func (p *onecol) Mul4(dst []int32, b []int8, w []uint32) error {
	if len(dst) != 4*p.m || len(b) != 512 {
		return indexpanel.ErrShape
	}
	for j := range 4 {
		if err := p.Mul1(dst[j*p.m:(j+1)*p.m], b[128*j:128*(j+1)], w); err != nil {
			return err
		}
	}
	return nil
}

// The controls count both conversion directions and all staging space.
// Storage is disjoint even if the ARM reader requires 8-byte alignment.
type oneControl struct {
	Plan
	m     int
	batch bool
}

func (p *oneControl) WorkLen4() int { return p.Plan.WorkLen4() + 128 + 4*p.m }
func (p *oneControl) Mul4(dst []int32, b []int8, w []uint32) error {
	if len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return indexpanel.ErrShape
	}
	n := p.Plan.WorkLen4()
	words := w[n : n+128]
	right := unsafe.Slice((*int8)(unsafe.Pointer(&words[0])), 512)
	out := unsafe.Slice((*int32)(unsafe.Pointer(&w[n+128])), 4*p.m)
	if p.batch {
		for i := range 128 {
			words[i] = uint32(uint8(b[i])) | uint32(uint8(b[i+128]))<<8 | uint32(uint8(b[i+256]))<<16 | uint32(uint8(b[i+384]))<<24
		}
		if err := p.Plan.Mul4(out, right, w[:n]); err != nil {
			return err
		}
		for i := range p.m {
			dst[i] = out[4*i]
			dst[i+p.m] = out[4*i+1]
			dst[i+2*p.m] = out[4*i+2]
			dst[i+3*p.m] = out[4*i+3]
		}
		return nil
	}
	for j := range 4 {
		for i, x := range b[j*128 : (j+1)*128] {
			words[i] = uint32(uint8(x))
		}
		if err := p.Plan.Mul4(out, right, w[:n]); err != nil {
			return err
		}
		for i := range p.m {
			dst[j*p.m+i] = out[4*i]
		}
	}
	return nil
}

func PrepareOnecol(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(OnecolNames) || k != 128 || m < 1 || m > 4096 || len(a) != 128*m {
		return nil, indexpanel.ErrShape
	}
	var p tritfew.Reader
	var err error
	switch id {
	case 0:
		p, err = tritdenseone.Pack(a, m)
	case 1, 7, 9:
		size := 2 * m
		for _, v := range a {
			size += int(v & 1)
		}
		q, e := indexpanel.PackTrit(a, m, 128, indexpanel.TritRaw, size, nil)
		if e != nil {
			return nil, e
		}
		if id == 1 {
			p = q
		} else {
			return &oneControl{q, m, id == 9}, nil
		}
	case 2:
		p, err = tritone.Pack(a, m)
	case 3:
		p, err = tritfew.Pack(a, m)
	case 4:
		p, err = tritfew.PackOptimal(a, m)
	case 5:
		p, err = tritfew.Choose(a, m)
	case 6:
		p, err = tritfew.Sample(a, m)
	case 8, 10:
		q, e := indexpanel.PackTritFive(a, m, 128, true)
		if e != nil {
			return nil, e
		}
		return &oneControl{q, m, id == 10}, nil
	}
	if err != nil {
		return nil, err
	}
	return &onecol{p, m}, nil
}
