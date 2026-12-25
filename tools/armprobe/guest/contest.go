//go:build arm.6 && armprobe && !columns && !purego

package main

import (
	"fmatrix/internal/method4"
	"fmatrix/tools/armprobe/wire"
)

const (
	contestStudy = 262144
	scansStudy   = 524288
	rebaseStudy  = 1048576
	rawStudy     = 2097152
	jointStudy   = 4194304
	scaleStudy   = 8388608
	stateStudy   = 16777216
	cutStudy     = 33554432
	shareStudy   = 67108864
	latticeStudy = 134217728
	priceStudy   = 268435456
	screenStudy  = 536870912
	offerStudy   = 1073741824
	bagStudy     = 2147483648
	mixBagStudy  = bagStudy | 2
	guardStudy   = bagStudy | 4
	cursorStudy  = bagStudy | 8
	autoStudy    = bagStudy | 16
)

// Time preparation and a complete fresh-right product for all families.
// Walks and edits may read already written entries in the destination.
func contestProduct(a, b []int8, want []int32, m, k int, reverse bool, study uint32) bool {
	if k%4 != 0 {
		return false
	}
	dst := region[int32](outputAddr, len(want)+1)
	names := method4.Names[:method4.GuestCount]
	switch study {
	case scansStudy:
		names = method4.ScanNames[:]
	case cursorStudy:
		names = method4.CursorNames[:]
	case autoStudy:
		names = []string{"prune-choice", "cursor-merge", "cursor-reg", "cursor-auto"}
	case guardStudy:
		names = method4.GuardNames[:method4.GuardGuestCount]
	case mixBagStudy:
		names = method4.MixBagNames[:method4.MixBagGuestCount]
	case bagStudy:
		names = method4.BagNames[:method4.BagGuestCount]
	case offerStudy:
		names = method4.OfferNames[:method4.OfferGuestCount]
	case screenStudy:
		names = method4.ScreenNames[:]
	case priceStudy:
		names = method4.PriceNames[:method4.PriceGuestCount]
	case latticeStudy:
		names = method4.LatticeNames[:]
	case shareStudy:
		names = method4.ShareNames[:method4.ShareGuestCount]
	case cutStudy:
		names = method4.CutNames[:method4.CutGuestCount]
	case stateStudy:
		names = method4.StateNames[:]
	case scaleStudy:
		names = method4.ScaleNames[:method4.ScaleGuestCount]
	case jointStudy:
		names = method4.JointNames[:method4.JointGuestCount]
	case rawStudy:
		names = method4.RawNames[:method4.RawGuestCount]
	case rebaseStudy:
		names = method4.RebaseNames[:]
	}
	for i := range names {
		id := i
		if reverse {
			id = len(names) - 1 - i
		}
		reset()
		put(uint32(id))
		start()
		p, err := method4.Prepare(names[id], a, m, k)
		end()
		if err != nil {
			return false
		}
		size, words := p.Bytes(), p.WorkLen4()
		if size < 0 || words < 0 || words >= wire.MaxWork/4 {
			return false
		}
		used := allocated()
		for _, x := range [...]int{size, 4 * words, int(used)} {
			put(uint32(x))
		}
		w := region[uint32](workAddr, words+1)
		for j := range w {
			w[j] = 0x761ede33
		}
		for j, v := range want {
			dst[j] = ^v
		}
		dst[len(want)] = 0x2e67ab13
		start()
		err = p.Mul4(dst[:len(want):len(want)], b, w[:words:words])
		end()
		if err != nil || allocated() != used || w[words] != 0x761ede33 || dst[len(want)] != 0x2e67ab13 {
			return false
		}
		for j, v := range want {
			if dst[j] != v {
				put(uint32(j + 1))
				put(uint32(dst[j]))
				put(uint32(v))
				return false
			}
		}
		put(0)
	}
	return true
}
