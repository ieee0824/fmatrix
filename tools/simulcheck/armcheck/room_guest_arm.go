//go:build arm && armprobe && roomprobe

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

var roomGuest struct {
	dst                  [12000]float32
	code                 [40960]byte
	right                [6500]byte
	repair               roomRepair
	forced, shared, wide bool
}

func guestDot(a, b []int8, n, col int) int {
	sum := 0
	for i, v := range a {
		sum += int(v) * int(b[i*n+col])
	}
	return sum
}
func guestReplace(dst []float32, a, b []int8, k, n, h, col int) {
	for row := range 2 {
		for j := range 3 {
			dst[row*n+j*h+col] = float32(guestDot(a[row*k:][:k], b, n, j*h+col))
		}
	}
}
func guestJoined(dst []float32, a, b []int8, k, n int, short bool) {
	v, d := joinChoice(k, short)
	h := n / 3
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
			roomGuest.forced = true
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
	for j := range span {
		var z float32
		for i := range k {
			x := int(a[i]) + v.a*int(a[k+i])
			val := 0
			for u, col := 0, j; col < h; u, col = u+1, col+span {
				val += d.weight[u] * int(b[i*n+d.pick[u]*h+col])
			}
			z += float32(x) * (float32(val) * scaledUnit)
		}
		pred := d.predict(v.a, h, span, j, dst[:n], dst[n:])
		if scaledFinite(z) && pred == int64(z*scaledBack) {
			continue
		}
		roomGuest.shared = true
		for col := j; col < h; col += span {
			guestReplace(dst, a, b, k, n, h, col)
		}
	}
}

// Model SGEMM with explicit one-thread FP32 loops. A and B are
// encoded once. After that only their compressed bytes can be read.
func guestRoom(dst []float32, a, b []int8, m, k, n int, direct bool) bool {
	h := n / 5
	codes := roomGuest.code[:(m*k+4)/5]
	for i := range codes {
		var x [5]int8
		copy(x[:], a[5*i:])
		codes[i] = tritCode(x[0], x[1], x[2], x[3], x[4])
	}
	right := roomGuest.right[:k*h]
	for i := range k {
		for j := range h {
			r := b[i*n+j:]
			right[i*h+j] = tritCode(r[0], r[h], r[2*h], r[3*h], r[4*h])
		}
	}
	t := ladderChoice(k, 2, true)
	roomGuest.repair.init(k)
	l := 2 * h
	end := m * n
	if !direct {
		layout := newRoom(m, k, n)
		if !layout.fits() {
			return false
		}
		input := dst[:k*l]
		for idx, code := range right {
			var q [7]int
			for i, x := range tritTable[code] {
				q[i] = int(x)
			}
			words := t.encode(q)
			pos := (idx/h)*l + idx%h
			input[pos] = float32(words[0]) * scaledUnit
			input[pos+h] = float32(words[1]) * scaledUnit
		}
		for r := m; r > 0; {
			count := layout.next(r, false, m)
			start := end - count*l
			if k*l+count*k > start {
				return false
			}
			left := dst[k*l:][:count*k]
			readRoomPanel(left, codes, (r-count)*k)
			for i := range count {
				for j := range l {
					var total float32
					for e := range k {
						total += left[i*k+e] * input[e*l+j]
					}
					dst[start+i*l+j] = total
				}
			}
			end = start
			r -= count
		}
	}
	for row := range m {
		for j := range h {
			var x [7]int
			redo := direct
			if !direct {
				at := end + row*l + j
				r, s := dst[at], dst[at+h]
				if scaledFinite(r) && scaledFinite(s) {
					z := [3]int{int(r * scaledBack), int(s * scaledBack)}
					x = t.recover(z, 0, k, func(int) int { redo = true; return 0 })
				} else {
					roomGuest.forced = true
					redo = true
				}
			}
			if redo {
				roomGuest.wide = true
				var total int64
				for i := range k {
					z := row*k + i
					total += int64(tritTable[codes[z/5]][z%5]) * roomGuest.repair.lookup[right[i*h+j]]
				}
				fixed := roomGuest.repair.restore(total)
				copy(x[:5], fixed[:])
			}
			for i := range 5 {
				dst[row*n+i*h+j] = float32(x[i])
			}
		}
	}
	return true
}

func run() {
	put(0x324d4953)
	vfp()
	tritTable, pairedTable = rowTables()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	offset := 4
	for range count {
		hdr := (*[8]uint32)(unsafe.Pointer(&data[offset]))
		offset += 32
		mode, m, k, n := int(hdr[0]), int(hdr[1]), int(hdr[2]), int(hdr[3])
		if m < 1 || m > 400 || k < 1 || k > 2048 || n < 1 || n > 147 || m*n > len(roomGuest.dst) || offset+(m+n)*k > len(data) {
			return
		}
		a := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), m*k)
		offset += m * k
		b := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), n*k)
		offset = (offset + n*k + 3) &^ 3
		dst := roomGuest.dst[:m*n]
		for i := range dst {
			dst[i] = 99999
		}
		roomGuest.forced, roomGuest.shared, roomGuest.wide = false, false, false
		if mode < 2 {
			guestJoined(dst, a, b, k, n, mode == 1)
		} else if !guestRoom(dst, a, b, m, k, n, mode == 3) {
			put(0xbad)
			return
		}
		if hdr[5] != 0 && !roomGuest.forced || hdr[6] != 0 && !roomGuest.shared || hdr[7] != 0 && !roomGuest.wide {
			put(0xbad)
			return
		}
		for _, v := range dst {
			put(math.Float32bits(v))
		}
	}
	put(0x444e4521)
}
