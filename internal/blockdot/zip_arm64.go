//go:build chainbench && !purego

package blockdot

import (
	"unsafe"

	"golang.org/x/sys/cpu"
)

//go:noescape
func dotZipWords4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotZipFour4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotZipEight4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotZipLong4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

// Zip4 owns an unchanged interval stream. The optional in-place change
// to exception words is private, so it cannot reach the ordinary reader.
type Zip4 struct {
	p     *Patch4
	mul   dotKernel
	order cellOrder
}

func PackZip4(src []int8, m, k int, mode string) (*Zip4, error) {
	if !cpu.ARM64.HasASIMDDP {
		return nil, ErrShape
	}
	var f dotKernel
	var unit uint
	reorder := true
	switch mode {
	case "zip-words8":
		f = dotZipLong4
		reorder = false
	case "zip-words":
		f = dotZipWords4
		reorder = false
	case "zip-four":
		f = dotZipFour4
		reorder = false
	case "zip-eight":
		f = dotZipEight4
		reorder = false
	case "vote-one":
		f, unit = dotZipFour4, 16
	case "vote-16":
		f, unit = dotZipFour4, 2
	case "vote-4":
		f, unit = dotZipFour4, 0
	default:
		return nil, ErrShape
	}
	p, err := PackChain4(src, m, k, false, false)
	if err != nil {
		return nil, err
	}
	var order cellOrder
	if reorder {
		order = chooseCells(p, unit)
	}
	if mode != "zip-words" && mode != "zip-words8" {
		planeGroups(p)
	}
	return &Zip4{p: p, mul: f, order: order}, nil
}

// Group only within a single row segment. Four old words become four
// halfword weights followed by four halfword indices. No padding, no
// secondary array, and no per-group descriptor. Preserve the 0..3 tail.
func planeGroups(p *Patch4) {
	i, t := 0, 0
	for _, d := range p.desc {
		n := int(d)
		if d&denseFlag != 0 {
			n = 0
			if d&mixedFlag != 0 {
				n = int(p.outside[t])
				t++
			}
			for d&1 != 0 {
				d = p.outside[t]
				t++
			}
		}
		end := i + n
		for ; i+4 <= end; i += 4 {
			x := p.sparse[i : i+4]
			u, v, w, z := x[0], x[1], x[2], x[3]
			x[0] = u&65535 | v<<16
			x[1] = w&65535 | z<<16
			x[2] = u>>20 | (v>>20)<<16
			x[3] = w>>20 | (z>>20)<<16
		}
		i = end
	}
	if i != len(p.sparse) || t != len(p.outside) {
		panic("blockdot: inconsistent zip layout")
	}
}

func (q *Zip4) Bytes() int    { return q.p.Bytes() + len(q.order.codes) }
func (q *Zip4) WorkLen4() int { return q.p.WorkLen4() }
func (q *Zip4) Groups() int   { return q.p.cellGroups() }

// Choices is used only for cross-checking the order before a benchmark.
func (q *Zip4) Choices() string {
	if len(q.order.codes) == 0 {
		return "-"
	}
	v := make([]byte, len(q.order.codes))
	for i, t := range q.order.codes {
		v[i] = '0' + t
	}
	return string(v)
}

func zipRight4(b []int8, w []uint32) {
	n := len(b) / 16
	if n != 0 {
		transpose4(&b[0], &w[0], n, 2)
	}
	clear(w[4*n:])
	for j := 4 * n; j < len(b)/4; j++ {
		for c := range 4 {
			w[4*n+2*(j&1)+c/2] |= uint32(uint8(b[4*j+c])) << (8*((j&2)>>1) + 16*(c&1))
		}
	}
}

func (q *Zip4) Mul4(dst []int32, b []int8, w []uint32) error {
	if q == nil || q.p == nil || len(dst) != 4*q.p.m || len(b) != 4*q.p.k || len(w) < q.WorkLen4() {
		return ErrShape
	}
	p := q.p
	if p.stride == 0 {
		clear(dst)
		return nil
	}
	if len(q.order.codes) == 0 {
		zipRight4(b, w[:q.WorkLen4()])
	} else {
		q.order.right(b, w[:q.WorkLen4()])
	}
	q.mul(&w[0], &dst[0], &p.desc[0], unsafe.SliceData(p.sparse), unsafe.SliceData(p.dense),
		unsafe.SliceData(p.outside), p.m, len(p.desc)/p.m)
	return nil
}
