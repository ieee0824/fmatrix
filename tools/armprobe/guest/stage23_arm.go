//go:build arm.6 && armprobe && indexprobe && digitprobe && paintprobe && zerofastprobe && rows23probe && switch23probe && switch23intoprobe && stage23probe && !purego

package main

import (
	"unsafe"

	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

const maxIndexRows = 16384

var checkedStage bool

// Run once per guest boot outside all measurement markers. A four-byte
// aligned row forces the ARM extractor, not the byte-aligned fallback.
func checkStageInputs() bool {
	var raw [32]uint32
	a := unsafe.Slice((*int8)(unsafe.Pointer(&raw[0])), 128)
	var dst [5]byte
	dst[0], dst[4] = 0x78, 0x19
	out := dst[1:4]
	for _, reg := range [2]bool{true, false} {
		for pos := 0; pos < 128; pos++ {
			a[(pos+1)%128], a[(pos+2)%128] = 1, 1
			for v := -128; v <= 127; v++ {
				if v == 0 || v == 1 {
					continue
				}
				a[pos] = int8(v)
				if indexpanel.ReadStage23(out, a, reg) == nil {
					return false
				}
			}
			a[pos], a[(pos+1)%128], a[(pos+2)%128] = 0, 0, 0
		}
		for d := 0; d <= 128; d++ {
			if d != 2 && d != 3 && indexpanel.ReadStage23(out, a, reg) == nil {
				return false
			}
			if d < 128 {
				a[(37*d+127)&127] = 1
			}
		}
		clear(a)
		if dst[0] != 0x78 || dst[4] != 0x19 {
			return false
		}
	}
	return true
}

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k != 128 || h[4] != 0 || h[5] != 0 || id < 0 || id >= len(method4.Stage23Names) {
		return plans, false
	}
	if !checkedStage {
		if !checkStageInputs() {
			return plans, false
		}
		checkedStage = true
	}
	before := allocated()
	start()
	p, err := method4.PrepareStage23(id, a, m, k)
	end()
	if err != nil {
		return plans, false
	}
	plans[0] = p
	put(0)
	put(allocated() - before)
	var hash, runs, body uint32
	if id < 8 {
		hash, runs, body = p.(*indexpanel.Switch23Plan).Audit23()
	} else {
		hash = p.(*indexpanel.Rows23Plan).AuditPred23()
	}
	put(hash)
	put(runs)
	put(body)
	return plans, true
}
