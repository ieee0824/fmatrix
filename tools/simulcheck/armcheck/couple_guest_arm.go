//go:build arm && armprobe && coupleprobe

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

var compactGuest struct {
	dst            [2 * 49]float32
	forced, shared bool
}

func guestDot(a, b []int8, n, col int) int {
	sum := 0
	for i, v := range a {
		sum += int(v) * int(b[i*n+col])
	}
	return sum
}
func guestLadder(dst []float32, a, b []int8, k, n, m int) {
	v := ladderChoice(k, m, false)
	h := n / (2*m + 1)
	for row := range 2 {
		left := a[row*k:][:k]
		support := 0
		for _, y := range left {
			if y != 0 {
				support++
			}
		}
		for col := range h {
			var z [3]float32
			for i, aa := range left {
				var digits [7]int
				for j := range 2*m + 1 {
					digits[j] = int(b[i*n+j*h+col])
				}
				t := v.encode(digits)
				for j := range m {
					z[j] += float32(aa) * (float32(t[j]) * scaledUnit)
				}
			}
			var raw [3]int
			miss := 0
			for j := range m {
				if !scaledFinite(z[j]) {
					miss |= 1 << j
					compactGuest.forced = true
				} else {
					raw[j] = int(z[j] * scaledBack)
				}
			}
			x := v.recover(raw, miss, support, func(pos int) int { return guestDot(left, b, n, pos*h+col) })
			for j := range 2*m + 1 {
				dst[row*n+j*h+col] = float32(x[j])
			}
		}
	}
}

func guestTwist(dst []float32, a, b []int8, k, n int) {
	h := n / 5
	count := (k + twistDepth - 1) / twistDepth
	for row := range 2 {
		left := a[row*k:][:k]
		for col := range h {
			var folded twistCode
			var direct [5]int32
			for idx := range count {
				begin, end := idx*k/count, (idx+1)*k/count
				var s, t float32
				support := 0
				for i := begin; i < end; i++ {
					var digits [5]int32
					for j := range 5 {
						digits[j] = int32(b[i*n+j*h+col])
					}
					words := twistEncode(digits, false)
					if left[i] != 0 {
						support++
					}
					s += float32(left[i]) * (float32(words[0]) * scaledUnit)
					t += float32(left[i]) * (float32(words[1]) * scaledUnit)
				}
				words, ok := twistRead(s, t)
				if !ok {
					compactGuest.forced = true
				}
				if ok && words.check(support, false) {
					folded[0] += words[0]
					folded[1] += words[1]
				} else {
					for j := range 5 {
						direct[j] += int32(guestDot(left[begin:end], b[begin*n:], n, j*h+col))
					}
				}
			}
			for j, d := range folded.decode(false) {
				dst[row*n+j*h+col] = float32(d + direct[j])
			}
		}
	}
}

func guestReplace(dst []float32, a, b []int8, k, n, h, col int) {
	for row := range 2 {
		for j := range 3 {
			dst[row*n+j*h+col] = float32(guestDot(a[row*k:][:k], b, n, j*h+col))
		}
	}
}
func guestCoupled(dst []float32, a, b []int8, k, n int) {
	v, h := coupleChoice(k, false), n/3
	wx, wy := 0, 0
	for i := range k {
		if a[i] != 0 {
			wx++
		}
		if a[i+k] != 0 {
			wy++
		}
	}
	for col := range h {
		var r, s float32
		for i := range k {
			x := int(a[i]) + v.a*int(a[k+i])
			y := int(b[i*n+col]) + v.b*int(b[i*n+h+col])
			z := int(b[i*n+h+col]) + v.b*int(b[i*n+2*h+col])
			r += float32(x) * (scaledUnit * float32(y))
			s += float32(x) * (scaledUnit * float32(z))
		}
		if !scaledFinite(r) || !scaledFinite(s) {
			compactGuest.forced = true
			guestReplace(dst, a, b, k, n, h, col)
			continue
		}
		x := v.guess(int(r*scaledBack), int(s*scaledBack))
		if !v.certify(x, wx, wy, false) {
			guestReplace(dst, a, b, k, n, h, col)
			continue
		}
		for j, z := range x {
			dst[j*h+col] = float32(z)
		}
	}
	span := v.checkWidth(h)
	for pos := range span {
		var check float32
		for i := range k {
			y := 0
			for col := pos; col < h; col += span {
				y = y*v.m + int(b[i*n+col])
			}
			check += float32(a[i+k]) * (float32(y) * scaledUnit)
		}
		estimate := 0
		for col := pos; col < h; col += span {
			estimate = estimate*v.m + int(dst[n+col])
		}
		if scaledFinite(check) && estimate == int(check*scaledBack) {
			continue
		}
		compactGuest.shared = true
		for col := pos; col < h; col += span {
			guestReplace(dst, a, b, k, n, h, col)
		}
	}
}

func run() {
	put(0x324d4953)
	vfp()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	offset := 4
	for range count {
		header := (*[4]uint32)(unsafe.Pointer(&data[offset]))
		offset += 16
		mode, k, n, kind := int(header[0]), int(header[1]), int(header[2]), int(header[3])
		if k < 1 || k > 8192 || n < 1 || n > 49 || offset+(2+n)*k > len(data) {
			return
		}
		a := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), 2*k)
		offset += 2 * k
		b := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), n*k)
		offset = (offset + n*k + 3) &^ 3
		dst := compactGuest.dst[:2*n]
		for i := range dst {
			dst[i] = 99999
		}
		compactGuest.forced, compactGuest.shared = false, false
		switch mode {
		case 0:
			guestLadder(dst, a, b, k, n, 2)
		case 1:
			guestTwist(dst, a, b, k, n)
		case 2:
			guestCoupled(dst, a, b, k, n)
		case 3:
			guestLadder(dst, a, b, k, n, 3)
		default:
			return
		}
		if (kind == 1 || kind == 2) && !compactGuest.forced || kind == 3 && !compactGuest.shared {
			put(0xbad)
			return
		}
		for _, v := range dst {
			put(math.Float32bits(v))
		}
	}
	put(0x444e4521)
}
