//go:build !armprobe && !purego

package indexpanel

import "golang.org/x/sys/cpu"

// RoundedRDMAvailable reports whether this process may use SQRDMLAH.
func RoundedRDMAvailable() bool { return cpu.ARM64.HasASIMDRDM }

//go:noescape
func roundedBlock(dst *uint32, seed uint64, delta *uint64, width, scalar int)

//go:noescape
func roundedRows(dst *int32, masks, work *uint32, coeff *int16, id int)

func roundBlockNative(dst []uint32, seed uint64, delta *uint64, width int, scalar bool) bool {
	kind := 0
	if scalar {
		kind = 1
	}
	roundedBlock(&dst[0], seed, delta, width, kind)
	return true
}

func (p *Rounded) scanNative(dst []int32, w []uint32) int {
	u := p.mask
	done := len(u.words)
	if p.mode >= Twin8 {
		done &^= 1
	}
	if done == 0 {
		return 0
	}
	var signs *int16
	if p.mode != Linear8 {
		signs = &p.coeff[0]
	}
	id := u.groups - 3
	if len(u.positions) == 32 {
		id += 3
	}
	scan := int(p.mode)
	if !RoundedRDMAvailable() {
		if p.mode == RDM8 {
			scan = int(Round8)
		}
		if p.mode >= Twin8 {
			scan += 2
		}
	}
	// The immutable private plan marks its last complete word or pair.
	// A single remaining row uses the same coefficient table in Go.
	roundedRows(&dst[0], &u.words[0], &w[0], signs, 6*scan+id)
	return done
}
