//go:build chainbench && !purego

package blockdot

import (
	"unsafe"

	"golang.org/x/sys/cpu"
)

//go:noescape
func dotSerial4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotRenamed4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotStaged4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotPaired4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotAhead4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotStride4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotScaled4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotSplit4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotExtract4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

type dotKernel func(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

// BenchSchedules4 binds all decoders to exactly the same input arrays.
// The caller has already transposed the right panel into buf.
func (p *Patch4) BenchSchedules4(dst []int32, buf []uint32) (map[string]func(), int, error) {
	if !cpu.ARM64.HasASIMDDP || p == nil || p.m == 0 || len(p.pairs) > 0 || p.stride == 0 ||
		len(dst) != 4*p.m || len(buf) < p.WorkLen4() {
		return nil, 0, ErrShape
	}
	groups, t := 0, 0
	for _, d := range p.desc {
		if d&denseFlag == 0 {
			groups += int(d) / 4
			continue
		}
		if d&mixedFlag != 0 {
			groups += int(p.outside[t]) / 4
			t++
		}
		for d&1 != 0 {
			d = p.outside[t]
			t++
		}
	}
	if t != len(p.outside) {
		panic("wrong continuation count")
	}
	out := make(map[string]func())
	for name, kernel := range map[string]dotKernel{
		"serial": dotSerial4, "renamed": dotRenamed4, "staged": dotStaged4, "paired": dotPaired4, "ahead": dotAhead4,
		"stride": dotStride4, "scaled": dotScaled4, "split": dotSplit4, "extract": dotExtract4,
	} {
		out[name] = func() {
			kernel(&buf[0], &dst[0], &p.desc[0], unsafe.SliceData(p.sparse), unsafe.SliceData(p.dense), unsafe.SliceData(p.outside), p.m, len(p.desc)/p.m)
		}
	}
	return out, groups, nil
}
