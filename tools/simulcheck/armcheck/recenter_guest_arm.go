//go:build arm && armprobe && recenterprobe

package main

import (
	"math"
	"unsafe"
)

func main() {}
func put(uint32)
func vfp()
func scaledFinite(v float32) bool {
	const edge = (1<<24 - 1) * scaledUnit
	return v >= -edge && v <= edge
}

var reGuest struct {
	a                                 [(2*prefixMax + 4) / 5]byte
	b                                 [2 * prefixMax]byte
	out                               [20]float32
	table                             [243][2]float32
	repair                            roomRepair
	over, redo, accept, shift, marker bool
}

func recodeInputs(a, b []int8, k int, pair bool) {
	g := &reGuest
	for i := range (len(a) + 4) / 5 {
		var x [5]int8
		copy(x[:], a[5*i:])
		g.a[i] = tritCode(x[0], x[1], x[2], x[3], x[4])
	}
	for l := range k {
		y := b[l*10:][:10]
		if pair {
			g.b[l*2] = tritCode(y[0], y[1], y[5], y[6], y[2])
			g.b[l*2+1] = tritCode(y[3], y[4], y[8], y[9], y[7])
		} else {
			for i := range 2 {
				g.b[l*2+i] = tritCode(y[i], y[i+2], y[i+4], y[i+6], y[i+8])
			}
		}
	}
}

func runRecenter(mode, k int) {
	g := &reGuest
	mixed := mode == 2
	st := reCount(k)
	g.table = prefixTable(mixed)
	g.repair.init(min(k, 3072))
	for i := range 2 {
		for j := range 2 {
			var p, r float32
			tag := uint16(reInit)
			tiny := uint16(reTinyInit)
			var packed [1]float32
			for step := range st {
				count := 0
				for l := step * k / st; l < (step+1)*k/st; l++ {
					idx := i*k + l
					a := tritTable[g.a[idx/5]][idx%5]
					v := g.table[g.b[2*l+j]]
					p += a * v[0]
					r += a * v[1]
					if a != 0 {
						count++
					}
				}
				v := reRule(count, step == 0, mode == 1, mixed)
				z, ok := twistRead(p, r)
				if !ok {
					g.over = true
				}
				if step != st-1 {
					y, next := reStep(z, tag, ok, v)
					check, code := reTinyStep(z, tiny, ok, v)
					reTinyWrite(packed[:], j, code)
					tiny = reTinyRead(packed[:], j)
					if tiny != code || (tiny == reTinyBad) != (next&reBad != 0) || tiny != reTinyBad && check != y {
						put(0xbad)
						return
					}
					if ok && tag&reBad == 0 && next&reBad == 0 && y != z {
						g.shift = true
					}
					p, r = float32(y[0])*scaledUnit, float32(y[1])*scaledUnit
					tag = next
				} else {
					check, compact := reTinyFinal(z, tiny, ok, v).decode(mixed)
					x, ok := reFinal(z, tag, ok, v).decode(mixed)
					if compact != ok || ok && x != check {
						put(0xbad)
						return
					}
					if !ok {
						g.redo = true
						exact := reRepair(&g.repair, g.a[:], i*k, k, g.b[:], 2, j)
						for d, v := range exact {
							x[d] = int32(v)
						}
					} else {
						g.accept = true
					}
					for d, v := range x {
						g.out[10*i+j+2*d] = float32(v)
					}
				}
			}
		}
	}
}
func runRePair(k int) {
	g := &reGuest
	steps := (k + 2047) / 2048
	for i := range 2 {
		for j := range 5 {
			var value float32
			for step := range steps {
				begin, end := step*k/steps, (step+1)*k/steps
				for l := begin; l < end; l++ {
					idx := i*k + l
					a := tritTable[g.a[idx/5]][idx%5]
					var b [5]float32
					readFive(b[:], g.b[2*l:][:2])
					value += a * b[j]
				}
				next := 0
				if end != k {
					next = (step+2)*k/steps - end
				}
				x, y, ok := rePairCheck(value, next)
				if next != 0 {
					if !ok {
						g.marker = true
						value = reMarker
					}
				} else {
					if !ok {
						g.redo = true
						x, y = rePairRepair(g.a[:], i*k, k, g.b[:], 5, j)
					} else {
						g.accept = true
					}
					g.out[10*i+j], g.out[10*i+5+j] = float32(x), float32(y)
				}
			}
		}
	}
}
func run() {
	put(0x324d4953)
	vfp()
	tritTable, pairedTable = rowTables()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	off := 4
	g := &reGuest
	for range count {
		hdr := (*[7]uint32)(unsafe.Pointer(&data[off]))
		off += 28
		mode, k := int(hdr[0]), int(hdr[1])
		if mode < 0 || mode > 3 || k < 1 || k > prefixMax || off+12*k > len(data) {
			return
		}
		a := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), 2*k)
		off += 2 * k
		b := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), 10*k)
		off += 10 * k
		g.over, g.redo, g.accept, g.shift, g.marker = false, false, false, false, false
		for i := range g.out {
			g.out[i] = 99999
		}
		recodeInputs(a, b, k, mode == 3)
		if mode == 3 {
			runRePair(k)
		} else {
			runRecenter(mode, k)
		}
		if hdr[2] != 0 && !g.over || hdr[3] != 0 && !g.redo || hdr[4] != 0 && !g.accept || hdr[5] != 0 && !g.shift || hdr[6] != 0 && !g.marker {
			put(0xbad)
			return
		}
		for _, v := range g.out {
			put(math.Float32bits(v))
		}
	}
	put(0x444e4521)
}
