//go:build arm.6 && armprobe && zeroprobe

// Bare-metal entry for the initial Raspberry Pi Zero. Never start this
// executable under an OS. Only the RAM probe calls board, not runtime.main.
package main

import (
	"unsafe"

	"fmatrix/internal/arbor"
	"fmatrix/internal/method4"
)

func board()
func main() { board() }

const (
	address = 0x01000000 + frameBytes
	dest    = address + frameBytes
	temp    = dest + (4 << 20)
	arena   = temp + (4 << 20)
	heapTop = 0x04000000
	guard   = 0x6b71ac23
)

func region[T any](base uintptr, n int) []T {
	return unsafe.Slice((*T)(unsafe.Pointer(base)), n)
}

var current method4.Plan

// Include one copy in dense setup for k divisible by 16, as in
// tools/armprobe/guest. IDs 16–20, 22–34, 64–66 and 68–97 have no dense control.
func prepare(s, id int, a []int8, m, k int) (method4.Plan, error) {
	if (s < 16 || s == 21 || (s >= 35 && s <= 59) || (s >= 61 && s <= 63) || s == 67) && id == 0 && k%16 == 0 {
		a = append([]int8(nil), a...)
	}
	switch s {
	case 1:
		return method4.PreparePaint(id, a, m, k)
	case 2:
		return method4.PrepareColex(id, a, m, k)
	case 3:
		return method4.PrepareRoutes(id, a, m, k)
	case 4:
		return method4.PrepareBiaxis(id, a, m, k)
	case 5:
		return method4.PrepareLayout(id, a, m, k)
	case 6:
		return method4.PrepareFast(id, a, m, k)
	case 7:
		return method4.PrepareBoundary(id, a, m, k)
	case 8:
		return method4.PrepareStrips(id, a, m, k)
	case 9:
		return method4.PrepareRows23(id, a, m, k)
	case 10:
		return method4.PrepareRadii(id, a, m, k)
	case 11:
		return method4.PrepareStreams23(id, a, m, k)
	case 12:
		return method4.PreparePascal(id, a, m, k)
	case 13:
		return method4.PrepareTwins(id, a, m, k)
	case 14:
		return method4.PrepareTrios(id, a, m, k)
	case 15:
		return method4.PrepareSwitch23(id, a, m, k)
	case 16:
		return method4.PrepareStage23(id, a, m, k)
	case 17:
		return method4.PrepareCensus(id, a, m, k)
	case 18:
		return method4.PrepareHop(id, a, m, k)
	case 19:
		return method4.PrepareRotor(id, a, m, k)
	case 20:
		return method4.PrepareHinge(id, a, m, k)
	case 21:
		return method4.PrepareCorpus128(id, a, m, k)
	case 22:
		return method4.PreparePairtrap(id, a, m, k)
	case 23:
		return method4.PrepareBases(id, a, m, k)
	case 24:
		return method4.PrepareSuffixes(id, a, m, k)
	case 25:
		return method4.PrepareVotes(id, a, m, k)
	case 26:
		return method4.PreparePeel(id, a, m, k)
	case 27:
		return method4.PrepareGrid(id, a, m, k)
	case 28:
		return method4.PrepareMargin(id, a, m, k)
	case 29:
		return method4.PrepareAnchor(id, a, m, k)
	case 30:
		return method4.PrepareDuo(id, a, m, k)
	case 31:
		return method4.PrepareTags(id, a, m, k)
	case 32:
		return method4.PreparePaths(id, a, m, k)
	case 33:
		return method4.PrepareHot(id, a, m, k)
	case 34:
		return method4.PrepareA32(id, a, m, k)
	case 35:
		return method4.PrepareOctets(id, a, m, k)
	case 36:
		return method4.PrepareAlternating(id, a, m, k)
	case 37:
		return method4.PrepareOpening(id, a, m, k)
	case 38:
		return method4.PrepareTurns(id, a, m, k)
	case 39:
		return method4.PrepareBraid(id, a, m, k)
	case 40:
		// With k=128 both A and B already end on 32-byte boundaries.
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareArbor(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 41:
		return method4.PrepareOverlap(id, a, m, k)
	case 42:
		return method4.PrepareShifts(id, a, m, k)
	case 43:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareBias(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 44:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareTiles(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 45:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareQuads(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 46:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareSprout(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 47:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareRibbon(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 48:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareThread(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 49:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PreparePairs512(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 50:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareGate(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 51:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PreparePosition(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 52:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareCompact512(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 53:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareReclaim(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 54:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareUnfold(id, a, m, k, region[byte](uintptr(address+offset), arbor.Size*arbor.Choices))
	case 55, 56:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		size := int(*(*uint32)(unsafe.Pointer(uintptr(address + 48))))
		packet := region[byte](uintptr(address+offset), size)
		if s == 55 {
			return method4.PrepareEmit(id, a, m, k, packet)
		}
		return method4.PrepareTransfer(id, a, m, k, packet)
	case 64:
		return method4.PrepareOnecol(id, a, m, k)
	case 65:
		return method4.PrepareGuardcol(id, a, m, k)
	case 66:
		return method4.PrepareSignbands(id, a, m, k)
	case 67:
		return method4.PrepareCircuit(id, a, m, k)
	case 68:
		return method4.PreparePasses(id, a, m, k)
	case 69:
		return method4.PrepareSeams(id, a, m, k)
	case 70, 71, 72, 73, 74, 77:
		return method4.PrepareLanes(id, a, m, k)
	case 75:
		return method4.PrepareBytePasses(id, a, m, k)
	case 97:
		return method4.PrepareLedge(id, a, m, k)
	case 96:
		return method4.PrepareVaried(id, a, m, k)
	case 95:
		return method4.PrepareShade(id, a, m, k)
	case 94:
		return method4.PrepareGap(id, a, m, k)
	case 93:
		return method4.PrepareNine(id, a, m, k)
	case 92:
		return method4.PrepareBundle(id, a, m, k)
	case 91:
		return method4.PrepareRelay(id, a, m, k)
	case 90:
		return method4.PrepareSlots(id, a, m, k)
	case 89:
		return method4.PrepareRegscan(id, a, m, k)
	case 88:
		return method4.PrepareShorten(id, a, m, k)
	case 87:
		return method4.PrepareAffine(id, a, m, k)
	case 86:
		return method4.PrepareJump(id, a, m, k)
	case 85:
		return method4.PrepareSplitvote(id, a, m, k)
	case 84:
		return method4.PreparePairvote(id, a, m, k)
	case 83:
		return method4.PreparePanel32(id, a, m, k)
	case 82:
		return method4.PrepareMend(id, a, m, k)
	case 81:
		return method4.PrepareFound(id, a, m, k)
	case 80:
		return method4.PrepareShift48(id, a, m, k)
	case 79:
		return method4.PrepareTrifold(id, a, m, k)
	case 76, 78:
		return method4.PrepareReflected(id, a, m, k)
	case 57:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareTrit(id, a, m, k, region[byte](uintptr(address+offset), 64+18*m))
	case 58:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		return method4.PrepareSplice(id, a, m, k, region[byte](uintptr(address+offset), 80+36*m))
	default:
		offset := 64 + m*128 + 512 + (16*m+31)&^31
		size := int(*(*uint32)(unsafe.Pointer(uintptr(address + 48))))
		if s == 63 {
			return method4.PrepareBipolar(id, a, m, k, region[byte](uintptr(address+offset), size))
		}
		if s == 62 {
			return method4.PrepareNarrow(id, a, m, k, region[byte](uintptr(address+offset), size))
		}
		if s == 61 {
			return method4.PrepareGray(id, a, m, k, region[byte](uintptr(address+offset), size))
		}
		return method4.PrepareBook(id, a, m, k, region[byte](uintptr(address+offset), size))
	}
}

// Inputs have already passed length, roster and CRC checks in the
// front end. No host-provided pointer is used by the program.
func dispatch() {
	box := region[uint32](0x00e00000, 16)
	cursor := &region[uint32](0x00e00100, 1)[0]
	m, k := int(box[1]), int(box[2])
	code, id, reps := int(box[3]), int(box[4]), int(box[5])
	box[6] = 1
	if m < 1 || m > maxRows || m > 16384 && code != 27 && code != 29 && code != 30 && code != 31 && code != 81 && code != 82 && code != 83 && code != 84 && code != 85 && code != 86 && code != 87 && code != 88 && code != 89 && code != 90 || k < 1 || k > 128 || reps < 1 || reps > 2048 {
		return
	}
	if code == 1 && (k != 128 || id < 0 || id >= len(method4.PaintNames)) ||
		code == 2 && (k < 2 || k > 22 || id < 0 || id >= len(method4.ColexNames)) ||
		code == 3 && (id < 0 || id >= len(method4.RoutesNames)) ||
		code == 4 && (id < 0 || id >= len(method4.BiaxisNames)) ||
		code == 5 && (k != 128 || id < 0 || id >= len(method4.LayoutNames)) ||
		code == 6 && (k != 128 || id < 0 || id >= len(method4.FastNames)) ||
		code == 7 && (k < 2 || k > 22 || id < 0 || id >= len(method4.BoundaryNames) ||
			m*4 >= plane || reps%4 != 0) ||
		code == 8 && (k != 128 || id < 0 || id >= len(method4.StripsNames)) ||
		code == 9 && (k != 128 || id < 0 || id >= len(method4.Rows23Names)) ||
		code == 10 && (k != 128 || id < 0 || id >= len(method4.RadiiNames)) ||
		code == 11 && (k != 128 || id < 0 || id >= len(method4.Streams23Names)) ||
		code == 12 && (k < 8 || k > 22 || id < 0 || id >= len(method4.PascalNames)) ||
		code == 13 && (k != 128 || id < 0 || id >= len(method4.TwinsNames)) ||
		code == 14 && (k != 64 && k != 128 || id < 0 || id >= len(method4.TriosNames)) ||
		code == 15 && (k != 128 || id < 0 || id >= len(method4.Switch23Names)) ||
		code == 16 && (k != 128 || id < 0 || id >= len(method4.Stage23Names)) ||
		code == 17 && (k%8 != 0 || id < 0 || id >= len(method4.CensusNames)) ||
		code == 18 && (k != 128 || id < 0 || id >= len(method4.HopNames)) ||
		code == 19 && (k != 128 || id < 0 || id >= len(method4.RotorNames)) ||
		code == 20 && (k != 128 || id < 0 || id >= len(method4.HingeNames)) ||
		code == 21 && (k != 128 || id < 0 || id >= len(method4.Corpus128Names)) ||
		code == 22 && (k != 128 || id < 0 || id >= len(method4.PairtrapNames)) ||
		code == 23 && (k != 128 || id < 0 || id >= len(method4.BasesNames)) ||
		code == 24 && (k != 128 || id < 0 || id >= len(method4.SuffixesNames)) ||
		code == 25 && (k != 128 || id < 0 || id >= len(method4.VotesNames)) ||
		code == 26 && (k != 128 || id < 0 || id >= len(method4.PeelNames)) ||
		code == 27 && (k != 128 || id < 0 || id >= len(method4.GridNames)) ||
		code == 28 && (k != 128 || id < 0 || id >= len(method4.MarginNames)) ||
		code == 29 && (k != 128 || id < 0 || id >= len(method4.AnchorNames)) ||
		code == 30 && (k != 128 || id < 0 || id >= len(method4.DuoNames)) ||
		code == 31 && (k != 128 || id < 0 || id >= len(method4.TagsNames)) ||
		code == 32 && (k != 128 || id < 0 || id >= len(method4.PathsNames)) ||
		code == 33 && (k != 128 || id < 0 || id >= len(method4.HotNames)) ||
		code == 34 && (k != 128 || id < 0 || id >= len(method4.A32Names)) ||
		code == 35 && (k != 128 || id < 0 || id >= len(method4.OctetsNames)) ||
		code == 36 && (k != 128 || id < 0 || id >= len(method4.AlternatingNames)) ||
		code == 37 && (k != 128 || id < 0 || id >= len(method4.OpeningNames)) ||
		code == 38 && (k != 128 || id < 0 || id >= len(method4.TurnsNames)) ||
		code == 39 && (k != 128 || id < 0 || id >= len(method4.BraidNames)) ||
		code == 40 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.ArborNames)) ||
		code == 41 && (k != 128 || id < 0 || id >= len(method4.OverlapNames)) ||
		code == 42 && (k != 128 || id < 0 || id >= len(method4.ShiftsNames)) ||
		code == 43 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.BiasNames)) ||
		code == 44 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.TilesNames)) ||
		code == 45 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.QuadsNames)) ||
		code == 46 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.SproutNames)) ||
		code == 47 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.RibbonNames)) ||
		code == 48 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.ThreadNames)) ||
		code == 49 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.Pairs512Names)) ||
		code == 50 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.GateNames)) ||
		code == 51 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.PositionNames)) ||
		code == 52 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.Compact512Names)) ||
		code == 53 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.ReclaimNames)) ||
		code == 54 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.UnfoldNames)) ||
		code == 55 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.EmitNames)) ||
		code == 56 && (k != 128 || m < arbor.Size || id < 0 || id >= len(method4.TransferNames)) ||
		code == 57 && (k != 128 || m > 4096 || id < 0 || id >= len(method4.TritNames)) ||
		code == 58 && (k != 128 || m > 4096 || id < 0 || id >= len(method4.SpliceNames)) ||
		code == 59 && (k != 128 || m > 4096 || id < 0 || id >= len(method4.BookNames)) ||
		code == 61 && (k != 128 || m > 4096 || id < 0 || id >= len(method4.GrayNames)) ||
		code == 62 && (k != 128 || m > 4096 || id < 0 || id >= len(method4.NarrowNames)) ||
		code == 63 && (k != 128 || m > 4096 || id < 0 || id >= len(method4.BipolarNames)) ||
		code == 64 && (k != 128 || m > 4096 || id < 0 || id >= len(method4.OnecolNames)) ||
		code == 65 && (k != 128 || m > 4096 || id < 0 || id >= len(method4.GuardcolNames)) ||
		code == 66 && (k != 128 || m > 4096 || id < 0 || id >= len(method4.SignbandsNames)) ||
		code == 67 && (k != 128 || id < 0 || id >= len(method4.CircuitNames)) ||
		code == 68 && (k != 128 || m > 4096 || id < 0 || id >= len(method4.PassesNames)) ||
		code == 69 && (k != 128 || m > 4096 || id < 0 || id >= len(method4.SeamsNames)) ||
		(code >= 70 && code <= 74 || code == 77) && (k != 128 || m > 4096 || id < 0 || id >= len(method4.LanesNames)) ||
		code == 75 && (k != 128 || m < 512 || m > 4096 || id < 0 || id >= len(method4.BytePassesNames)) ||
		(code == 76 || code == 78) && (k != 128 || m < 32 || m > 4096 || id < 0 || id >= len(method4.ReflectedNames)) ||
		code == 79 && (k != 128 || m < 32 || m > 4096 || id < 0 || id >= len(method4.TrifoldNames)) ||
		code == 80 && (k != 128 || m < 32 || m > 4096 || id < 0 || id >= len(method4.Shift48Names)) ||
		code == 81 && (k != 128 || id < 0 || id >= len(method4.FoundNames)) ||
		code == 82 && (k != 128 || id < 0 || id >= len(method4.MendNames)) ||
		code == 83 && (k != 128 || id < 0 || id >= len(method4.Panel32Names)) ||
		code == 84 && (k != 128 || id < 0 || id >= len(method4.PairvoteNames)) ||
		code == 85 && (k != 128 || id < 0 || id >= len(method4.SplitvoteNames)) ||
		code == 86 && (k != 128 || id < 0 || id >= len(method4.JumpNames)) ||
		code == 87 && (k != 128 || id < 0 || id >= len(method4.AffineNames)) ||
		code == 88 && (k != 128 || id < 0 || id >= len(method4.ShortenNames)) ||
		code == 89 && (k != 128 || id < 0 || id >= len(method4.RegscanNames)) ||
		code == 90 && (k != 128 || id < 0 || id >= len(method4.SlotsNames)) ||
		code == 91 && (k != 128 || id < 0 || id >= len(method4.RelayNames)) ||
		code == 92 && (k != 128 || id < 0 || id >= len(method4.BundleNames)) ||
		code == 93 && (k != 128 || id < 0 || id >= len(method4.NineNames)) ||
		code == 94 && (k != 128 || id < 0 || id >= len(method4.GapNames)) ||
		code == 95 && (k != 128 || id < 0 || id >= len(method4.ShadeNames)) ||
		code == 96 && (k != 128 || id < 0 || id >= len(method4.VariedNames)) ||
		code == 97 && (k != 128 || id < 0 || id >= len(method4.LedgeNames)) ||
		code < 1 || code == 60 || code > 97 {
		return
	}
	rhs := uintptr(address + 64 + (m*k+31)&^31)
	expected := rhs + uintptr((4*k+31)&^31)
	if expected+uintptr(16*m) > dest || 16*m+4 > temp-dest {
		return
	}
	if (code == 40 || code == 43 || code == 44 || code == 45 || code == 46 || code == 47 || code == 48 || code == 49 || code == 50 || code == 51 || code == 52 || code == 53 || code == 54 || code == 55 || code == 56) && expected+uintptr((16*m+31)&^31)+arbor.Size*arbor.Choices > dest {
		return
	}
	if code >= 55 {
		// A compact list of schedules can exceed the older per-row reserve.
		// Check the whole frame before prepare forms the variable-size slice.
		off := expected + uintptr((16*m+31)&^31) - address
		n := uintptr(*(*uint32)(unsafe.Pointer(uintptr(address + 48))))
		size := uintptr(*(*uint32)(unsafe.Pointer(uintptr(address + 4))))
		if code == 57 && n != uintptr(64+18*m) || code == 58 && n != uintptr(80+36*m) ||
			(code >= 64 && code <= 97) && n != 0 || (code == 59 || code >= 61 && code <= 63) && (n < 320 || n > 1<<20) || code < 57 && n < 1104 ||
			n > frameBytes || size > frameBytes-20 || off+((n+31)&^31) != size {
			return
		}
	}
	if box[0] == 1 {
		*cursor = arena
		p, err := prepare(code, id, region[int8](address+64, m*k), m, k)
		if err != nil || p == nil || *cursor > heapTop {
			box[6] = 2
			return
		}
		n := p.WorkLen4()
		if n < 0 || n >= (arena-temp)/4 {
			box[6] = 3
			return
		}
		current = p
		box[7] = uint32(p.Bytes())
		box[8] = uint32(4 * n)
		box[9] = *cursor - arena
		box[6] = 0
		return
	}
	if current == nil || *cursor != arena+box[9] {
		box[6] = 4
		return
	}
	n := int(box[8]) / 4
	dst := region[int32](dest, 4*m+1)
	scratch := region[uint32](temp, n+1)
	b := region[int8](rhs, k*4)
	want := region[int32](expected, m*4)
	if code == 7 {
		runBoundary(box, cursor, b, scratch, want)
		return
	}
	vals, w := dst[:m*4:m*4], scratch[:n:n]
	switch box[0] {
	case 2:
		for i := range scratch {
			scratch[i] = guard
		}
		dst[m*4] = guard
		for i, v := range want {
			vals[i] = ^v
		}
		if current.Mul4(vals, b, w) != nil {
			box[6] = 5
			return
		}
	case 3:
		if code == 37 || code == 39 || code >= 72 && code <= 74 || code == 77 {
			// A fixed number of products from a raw matrix. Each plan lives only until
			// the next rewind. Phase 4 checks dst and guards without using
			// the old plan referenced by current.
			raw := region[int8](address+64, m*k)
			uses := 1
			if code == 77 {
				uses = 3
			} else if code >= 72 {
				uses = 1 << (code - 72)
			}
			for range reps {
				*cursor = arena
				p, err := prepare(code, id, raw, m, k)
				if err != nil || p == nil || *cursor != arena+box[9] {
					box[6] = 6
					return
				}
				for range uses {
					if p.Mul4(vals, b, w) != nil || *cursor != arena+box[9] {
						box[6] = 6
						return
					}
				}
			}
			box[6] = 0
			return
		}
		for range reps {
			if current.Mul4(vals, b, w) != nil {
				box[6] = 6
				return
			}
		}
		box[6] = 0
		return
	case 4:
	default:
		return
	}
	if dst[m*4] != guard || scratch[n] != guard || *cursor != arena+box[9] {
		box[6] = 7
		return
	}
	for i, v := range want {
		if vals[i] != v {
			box[6] = 8
			box[10] = uint32(i + 1)
			return
		}
		// Make a non-writing kernel fail even after a correct warm-up.
		if box[0] == 2 {
			vals[i] = ^v
		}
	}
	box[6] = 0
}
