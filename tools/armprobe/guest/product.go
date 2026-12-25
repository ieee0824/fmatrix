//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/panel"
	"fmatrix/tools/armprobe/wire"
)

// PMM1. All operands and results use the public row-major layout.
// No transposed copy of the right or result is provided.
const productMagic = 0x314d4d50

// Select a small fixed subset of public methods. In this mode only,
// v[5] in the local frame is the additional offset of B in bytes.
const pairStudy = 256

func products(h []uint32) bool {
	flags := h[3] &^ 1
	if h[1] < 32 || h[1] > wire.MaxInput || (flags != 0 && flags != 2 && flags != 6 && flags != 10 && flags != 26 && flags != 58 && flags != 64 && flags != 128 && flags != pairStudy && flags != 512 && flags != 1024 && flags != 2048 && flags != rightStudy && flags != countdownStudy && flags != entryStudy && flags != directStudy && flags != factorStudy && flags != gatherStudy && flags != contestStudy && flags != scansStudy && flags != rebaseStudy && flags != rawStudy && flags != jointStudy && flags != scaleStudy && flags != stateStudy && flags != cutStudy && flags != shareStudy && flags != latticeStudy && flags != priceStudy && flags != screenStudy && flags != offerStudy && flags != bagStudy && flags != mixBagStudy && flags != guardStudy && flags != cursorStudy && flags != autoStudy) {
		return false
	}
	calibrateBranches()
	pos, limit := uintptr(inputAddr+32), uintptr(inputAddr+h[1])
	for idx := uint32(0); idx < h[2]; idx++ {
		if pos+32 > limit {
			return false
		}
		v := region[uint32](pos, 8)
		m, k, n := int(v[1]), int(v[2]), int(v[3])
		if m < 1 || n < 1 || k < 1 || k > panel.MaxInner || m > wire.MaxInput/k || n > wire.MaxInput/k || m > (wire.MaxOutput/4-1)/n {
			return false
		}
		off := int(v[4])
		if off < 0 || off > 3 {
			return false
		}
		b0 := (32 + off + m*k + 31) &^ 31
		if flags == pairStudy {
			if v[5] > 3 || off != 0 {
				return false
			}
			b0 += int(v[5])
		}
		c0 := (b0 + k*n + 31) &^ 31
		size := (c0 + m*n*4 + 31) &^ 31
		if int(v[0]) != size || pos+uintptr(size) > limit {
			return false
		}
		a := region[int8](pos+32+uintptr(off), m*k)
		b := region[int8](pos+uintptr(b0), k*n)
		want := region[int32](pos+uintptr(c0), m*n)
		put(idx + 1)
		if flags == contestStudy || flags == scansStudy || flags == rebaseStudy || flags == rawStudy || flags == jointStudy || flags == scaleStudy || flags == stateStudy || flags == cutStudy || flags == shareStudy || flags == latticeStudy || flags == priceStudy || flags == screenStudy || flags == offerStudy || flags == bagStudy || flags == mixBagStudy || flags == guardStudy || flags == cursorStudy || flags == autoStudy {
			if n != 4 || off != 0 || !contestProduct(a, b, want, m, k, h[3]&1 != 0, flags) {
				return false
			}
			pos += uintptr(size)
			continue
		}
		if flags == factorStudy || flags == gatherStudy {
			if n != 4 || off != 0 || !factorProduct(a, b, want, m, k, h[3]&1 != 0, flags == gatherStudy) {
				return false
			}
			pos += uintptr(size)
			continue
		}
		if flags == pairStudy {
			methods := [...]panel.Format{panel.Dense, panel.CSR, panel.LocalChain, panel.LocalPairs}
			for i := range methods {
				j := i
				if h[3]&1 != 0 {
					j = len(methods) - 1 - i
				}
				put(uint32(methods[j]))
				if !productPanel(a, b, want, m, k, n, methods[j], pairStudy|26) {
					return false
				}
			}
			pos += uintptr(size)
			continue
		}
		if flags == 512 || flags == 1024 || flags == 2048 || flags == rightStudy || flags == countdownStudy || flags == entryStudy || flags == directStudy {
			if n != 4 || off != 0 || !octetProduct(a, b, want, m, k, h[3]&1 != 0, flags) {
				return false
			}
			pos += uintptr(size)
			continue
		}
		if flags == 128 {
			if n != 4 || off != 0 || !cellProduct(a, b, want, m, k, h[3]&1 != 0) {
				return false
			}
			pos += uintptr(size)
			continue
		}
		if flags == 64 {
			if n != 4 || off != 0 || v[5] > 1 {
				return false
			}
			shifts := [...]int{0, 32, 1024, 2048}
			count := 1 + 3*int(v[5])
			for t := range count {
				j := t
				if h[3]&1 != 0 {
					j = count - 1 - t
				}
				put(uint32(shifts[j]))
				if !halfProduct(a, b, want, m, k, shifts[j], h[3]&1 != 0) {
					return false
				}
			}
			pos += uintptr(size)
			continue
		}
		count := int(panel.WideShared) + 1
		patch := h[3]&2 != 0
		if patch {
			count = int(panel.SharedPatchBytes) + 1
		}
		if flags == 10 {
			count = int(panel.SharedTwoBytes) + 1
		}
		if flags == 26 {
			count = int(panel.SharedChainBytes) + 1
		}
		if flags == 58 {
			count = int(panel.LocalCover) + 1
		}
		if h[3]&4 != 0 && !choosePanels(a, m, k, n, h[3]&1 != 0) {
			return false
		}
		for j := range count {
			kind := j
			if h[3]&1 != 0 {
				kind = count - 1 - j
			}
			put(uint32(kind))
			if !productPanel(a, b, want, m, k, n, panel.Format(kind), flags) {
				return false
			}
		}
		pos += uintptr(size)
	}
	return pos == limit
}

// The policy executes before any left format is built. No right
// operand, precomputed result or counters are passed to Select.
func choosePanels(a []int8, m, k, n int, reverse bool) bool {
	horizons := [...]int{1, 2, 10, 100, 1000, 0}
	for i := range horizons {
		j := i
		if reverse {
			j = len(horizons) - 1 - i
		}
		uses := horizons[j]
		reset()
		start()
		kind, err := panel.Select(a, m, k, n, uses)
		end()
		if err != nil || allocated() != 0 {
			return false
		}
		put(uint32(uses))
		put(uint32(kind))
	}
	return true
}

func productPanel(a, b []int8, want []int32, m, k, n int, kind panel.Format, flags uint32) bool {
	reset()
	start()
	p, err := panel.Prepare(a, m, k, kind)
	end()
	if err != nil {
		return false
	}
	arenaBytes := allocated()
	ss := p.Storage()
	s, err := p.Sizes(n)
	if err != nil || allocated() != arenaBytes || s.Bytes() > wire.MaxWork-128 {
		return false
	}
	put(uint32(ss.Bytes))
	put(uint32(ss.Records))
	put(uint32(ss.DensePairs))
	put(uint32(ss.DenseSegments))
	put(uint32(s.Right))
	put(uint32(s.Table))
	put(uint32(s.Output))
	put(arenaBytes)
	if flags&2 != 0 {
		put(uint32(ss.MixedSegments))
	}
	if flags&8 != 0 {
		put(uint32(ss.SecondSegments))
	}
	if flags&16 != 0 {
		put(uint32(ss.ExtraRanges))
	}
	if flags&pairStudy != 0 {
		put(uint32(ss.OrderBytes))
	}
	// Keep all three scratch areas and the result individually guarded.
	tableBase := uintptr(workAddr) + uintptr((s.Right+32)&^31)
	tmpBase := tableBase + uintptr((4*s.Table+32)&^31)
	vec := region[int8](workAddr, s.Right+1)
	tab := region[uint32](tableBase, s.Table+1)
	tmp := region[int32](tmpBase, s.Output+1)
	out := region[int32](outputAddr, len(want)+1)
	for i := range vec {
		vec[i] = -7
	}
	for i := range tab {
		tab[i] = 0x52d712cd
	}
	for i := range tmp {
		tmp[i] = -1307
	}
	for i := range out {
		out[i] = 0x6ab76ab7
	}
	w := panel.Workspace{Right: vec[:s.Right:s.Right], Table: tab[:s.Table:s.Table], Output: tmp[:s.Output:s.Output]}
	dst := out[:len(want):len(want)]
	start()
	err = p.Mul(dst, b, n, w)
	end()
	if err != nil || allocated() != arenaBytes || vec[s.Right] != -7 || tab[s.Table] != 0x52d712cd || tmp[s.Output] != -1307 || out[len(want)] != 0x6ab76ab7 {
		return false
	}
	for i, y := range want {
		if dst[i] != y {
			put(uint32(i + 1))
			put(uint32(dst[i]))
			put(uint32(y))
			return false
		}
	}
	put(0)
	return true
}
