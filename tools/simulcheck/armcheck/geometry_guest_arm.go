//go:build arm && armprobe && geometryprobe

package main

import (
	"math"
	"unsafe"
)

func put(x uint32)
func vfp()
func main() {}

func geoGuestDot(a, b []int8, m, k, n, col int) (v geoAnswer) {
	for row := range m {
		for l := range k {
			v[row] += int(a[row*k+l]) * int(b[l*n+col])
		}
	}
	return
}

// Neither Gram matrix needs to be stored on this guest. Form the
// matching entries of their upper triangles at the same time.
func geoGuestMoment(a, b []int8, c, k, n int) (answer int64) {
	for i := range k {
		for j := i; j < k; j++ {
			left, right := 0, 0
			for x := range 2 * c {
				left += int(a[x*k+i]) * int(a[x*k+j])
			}
			for y := range n {
				right += int(b[i*n+y]) * int(b[j*n+y])
			}
			if i != j {
				left *= 2
			}
			answer += int64(left * right)
		}
	}
	return
}

func run() {
	put(0x324d4953)
	vfp()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	off := 4
	for range count {
		header := (*[4]uint32)(unsafe.Pointer(&data[off]))
		c, k, n, special := int(header[0]), int(header[1]), int(header[2]), header[3] != 0
		m := 3 * c
		off += 16
		if c != 1 && c != 2 && c != 4 || k < 1 || k > 1024 || n < 1 || n > 17 || off+(m+n)*k > len(data) {
			return
		}
		a := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), m*k)
		off += m * k
		b := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), k*n)
		off = (off + k*n + 3) &^ 3
		var out [17]geoAnswer
		var stat [6]uint32
		var score int64
		var head int
		for j := range n {
			var mass geoQuad
			var actual [4]float32
			for l := range k {
				var x, y, h geoQuad
				for i := range c {
					x[i] = int(a[i*k+l])
					y[i] = int(a[(i+c)*k+l])
					h[i] = int(a[(i+2*c)*k+l])
				}
				term := geoPack(c, x, y, h)
				for i := range c {
					actual[i] += float32(term[i]) * float32(b[l*n+j])
					mass[i] += oddAbs(term[i])
				}
			}
			var z geoQuad
			bad := false
			for i := range c {
				z[i] = int(actual[i])
				if oddAbs(z[i]) > min(1<<25-mass[i], 1<<24-512) {
					bad = true
				}
			}
			head = z[0]
			var v geoAnswer
			var tie bool
			switch {
			case bad:
				stat[0]++
			case c == 1:
				v = squareNearest(z[0])
			case c == 2:
				var slow bool
				v, slow, tie = diamondNearest(z[0], z[1])
				if slow {
					stat[2]++
				}
			case c == 4:
				var passes int
				v, passes, tie = octetNearest(z)
				if passes > 1 {
					stat[2]++
				}
				if passes > 2 {
					stat[3]++
				}
			}
			if tie {
				stat[1]++
			}
			if bad || tie {
				v = geoGuestDot(a, b, m, k, n, j)
			}
			out[j] = v
			score += int64(v.energy(c))
		}
		target := geoGuestMoment(a, b, c, k, n)
		if target < score {
			return
		}
		if target != score {
			stat[4] = uint32(target - score)
			stat[5]++
			for j := range n {
				out[j] = geoGuestDot(a, b, m, k, n, j)
			}
		}
		for j := range n {
			for i := range m {
				put(math.Float32bits(float32(out[j][i])))
			}
		}
		if special {
			put(uint32(head))
		}
		for _, v := range stat {
			put(v)
		}
	}
}
