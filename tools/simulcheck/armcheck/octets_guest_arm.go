//go:build arm && armprobe && octetsprobe

package main

import (
	"math"
	"unsafe"
)

func put(uint32)
func vfp()
func main() {}

const scaledUnit float32 = 0x1p104
const scaledBack float32 = 0x1p-104

func scaledFinite(v float32) bool {
	const edge = (1<<24 - 1) * scaledUnit
	return v >= -edge && v <= edge
}

var digitGuest struct {
	dst  [4 * 8 * 40]float32
	code [(4*640 + 4) / 5]byte
	left [4 * 640]float32
}

func guestOctets(dst []float32, a, b []int8, k, h int) bool {
	n := 8 * h
	for row := range 4 {
		for col := range h {
			var z [3]float32
			for l := range k {
				var item [8]int
				for j := range item {
					item[j] = int(b[l*n+j*h+col])
				}
				x := octetEncode(item)
				for j, y := range x {
					z[j] += float32(a[row*k+l]) * float32(y)
				}
			}
			obs := [3]int{int(z[0]), int(z[1]), int(z[2])}
			v, ok := octetSmall(obs)
			full := octetExact(obs)
			if ok && v != full {
				return false
			}
			if !ok {
				v = full
			}
			for j, t := range v {
				dst[row*n+j*h+col] = float32(t)
			}
		}
	}
	return true
}

func guestPowers(dst []float32, a, b []int8, k, h int) uint32 {
	codes := digitGuest.code[:(len(a)+4)/5]
	for i := range codes {
		var p [5]int8
		copy(p[:], a[5*i:])
		codes[i] = tritCode(p[0], p[1], p[2], p[3], p[4])
	}
	left := digitGuest.left[:len(a)]
	simple := readPowersLeft(left, codes, k)
	v := duetChoice(k)
	n := 5 * h
	for row := range 4 {
		for col := range h {
			var x, y float32
			for l := range k {
				var q [5]int
				for j := range q {
					q[j] = int(b[l*n+j*h+col])
				}
				p, r := encodePowers(q)
				if !simple {
					p, r = v.encode(q)
				}
				x += left[row*k+l] * (float32(p) * scaledUnit)
				y += left[row*k+l] * (float32(r) * scaledUnit)
			}
			var d [5]int
			if scaledFinite(x) && scaledFinite(y) {
				t, u := int(x*scaledBack), int(y*scaledBack)
				if simple {
					d = decodePowers(t, u)
				} else {
					d = v.decode(t, u)
				}
			} else {
				if simple {
					return 2
				}
				for l := range k {
					for j := range d {
						d[j] += int(a[row*k+l]) * int(b[l*n+j*h+col])
					}
				}
			}
			for j, t := range d {
				dst[row*n+j*h+col] = float32(t)
			}
		}
	}
	if simple {
		return 0
	}
	return 1
}

func run() {
	put(0x324d4953)
	vfp()
	tritTable, pairedTable = rowTables()
	powersWeight = powerWeights()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	offset := 4
	for range count {
		hdr := (*[3]uint32)(unsafe.Pointer(&data[offset]))
		k, h := int(hdr[0]), int(hdr[1])
		offset += 12
		const m = 4
		width := int(hdr[2])
		n := width * h
		if h < 1 || h > 40 || k < 1 || k > 640 || width != 5 && width != 8 || width == 8 && k > octetLimit || offset+(m+n)*k > len(data) {
			return
		}
		a := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), m*k)
		offset += m * k
		b := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), n*k)
		offset = (offset + n*k + 3) &^ 3
		dst := digitGuest.dst[:m*n]
		var alt uint32
		if width == 5 {
			alt = guestPowers(dst, a, b, k, h)
		} else if !guestOctets(dst, a, b, k, h) {
			put(0xbad)
			return
		}
		for _, v := range dst {
			put(math.Float32bits(v))
		}
		put(alt)
	}
	put(0x444e4521)
}
