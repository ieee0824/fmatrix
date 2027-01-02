//go:build arm && armprobe && weaveprobe

package main

import (
	"math"
	"unsafe"
)

func put(uint32)
func vfp()
func main() {}
func scaledFinite(v float32) bool {
	const edge = (1<<24 - 1) * scaledUnit
	return v >= -edge && v <= edge
}

const weQ = 10

var byteGuest struct {
	t        weTables
	a        [(2*1152 + 4) / 5]byte
	b        [1152 * 55]byte
	panel    [90]float32
	raw      [180]float32
	out      [480]float32
	st       weRetry
	accepted bool
}

func weaveGuestOne(f weKind, k int, b []int8) {
	g := &byteGuest
	v := &g.t.rule
	g.st = weRetry{}
	g.accepted = false
	stride := f.stride(weQ)
	for i := range g.raw {
		g.raw[i] = 0
	}
	for i := range g.out {
		g.out[i] = 99999
	}
	for l := range k {
		code := g.b[l*stride:][:stride]
		f.store(code, b[240*l:], weQ)
		g.t.row(g.panel[:], code, weQ, f)
		for i := range 2 {
			at := i*k + l
			a := tritTable[g.a[at/5]][at%5]
			for j, h := range g.panel {
				g.raw[i*90+j] += a * h
			}
		}
	}
	for i := range 2 {
		src, dst := g.raw[i*90:][:90], g.out[i*240:][:240]
		for j := range weQ {
			delta := src[80+j]
			damaged := false
			for pos := range 8 {
				idx := pos*weQ + j
				if !scaledFinite(src[idx]) {
					damaged = true
					continue
				}
				raw := int(src[idx] * scaledBack)
				x := centeredOdd(raw, v.b)
				u := (raw - x) / v.b
				w := centeredOdd(u, v.c)
				dst[idx], dst[80+idx], dst[160+idx] = float32(x), float32(w), float32((u-w)/v.c)
				delta -= scaledUnit * float32(v.weights[pos]) * float32(w)
			}
			if damaged || delta != 0 {
				f.retry(v, g.a[:], i*k, k, g.b[:], weQ, j, src, dst, &g.st)
			} else {
				g.accepted = true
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
	g := &byteGuest
	off := 4
	for range count {
		hdr := (*[6]uint32)(unsafe.Pointer(&data[off]))
		off += 24
		k := int(hdr[0])
		if k < 1 || k > 1152 || off+242*k > len(data) {
			return
		}
		a := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), 2*k)
		off += 2 * k
		b := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), 240*k)
		off = (off + 240*k + 3) &^ 3
		for i := range (len(a) + 4) / 5 {
			var x [5]int8
			copy(x[:], a[i*5:])
			g.a[i] = tritCode(x[0], x[1], x[2], x[3], x[4])
		}
		g.t.init(weRule(k, hdr[1] != 0))
		for f := weSeven; f <= wePlanes; f++ {
			weaveGuestOne(f, k, b)
			if hdr[2] != 0 && g.st.main == 0 || hdr[3] != 0 && g.st.check == 0 || hdr[4] != 0 && g.st.lanes == 0 || hdr[5] != 0 && !g.accepted {
				put(0xbad)
				return
			}
			for _, v := range g.out {
				put(math.Float32bits(v))
			}
		}
	}
	put(0x444e4521)
}
