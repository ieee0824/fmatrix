//go:build arm && armprobe && certprobe

package main

import (
	"math"
	"unsafe"
)

func put(x uint32)
func vfp()
func main() {}

// Reuse checkrow.go and digitcore.go with fixed storage, no Go runtime
// initialization and only one right operand. Private generated inputs.
type rowData struct {
	m, k, n int
	a       []int8
	b       [1][]int8
}

var cert struct {
	left    [28 * 2047]float32
	prod    [28 * 65]float32
	dst     [42 * 65]float32
	base    [14]int
	weight  [42]int
	packets [14]carryPacket
}

func runCarry(r *rowData, h int) bool {
	n, k := r.n, r.k
	p := carryRows{h: h, left: cert.left[:2*h*k], weight: cert.weight[:3*h],
		base: cert.base[:h], packets: cert.packets[:0]}
	p.pack(r)
	dst := cert.dst[:3*h*n]
	for i := range h + len(p.packets) {
		for col := range n {
			var sum float32
			for j := range k {
				sum += p.left[i*k+j] * float32(r.b[0][j*n+col])
			}
			cert.prod[i*n+col] = sum
		}
	}
	var st carryStats
	const bias = float32(1.5 * (1 << 23))
	for g, pk := range p.packets {
		u, v := float32(1)/float32(pk.b), float32(1)/float32(pk.b*pk.b)
		for col := range n {
			power, d := 1, int(cert.prod[(h+g)*n+col])
			for i := pk.first; i < pk.first+pk.count; i++ {
				index := i*n + col
				z := cert.prod[index]
				q := float32(float32(z*u)+bias) - bias
				high := float32(float32(z*v)+bias) - bias
				x, y := z-float32(pk.b)*q, q-float32(pk.b)*high
				if int(x)+pk.b*(int(y)+pk.b*int(high)) != int(z) {
					return false
				}
				dst[index], dst[index+h*n], dst[index+2*h*n] = x, y, high
				d -= power * (int(y) - pk.u*int(x))
				power *= pk.m
			}
			if d != 0 {
				p.repair(r, pk, dst, 0, col, d, &st)
			}
		}
	}
	for _, x := range dst[:r.m*n] {
		put(math.Float32bits(x))
	}
	return true
}

func run() {
	put(0x324d4953)
	vfp()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	off := 4
	for range count {
		header := (*[3]uint32)(unsafe.Pointer(&data[off]))
		off += 12
		m, k, n := int(header[0]), int(header[1]), int(header[2])
		if m < 1 || m > 42 || k < 1 || k > 2047 || n < 1 || n > 65 || off+m*k+k*n > len(data) {
			return
		}
		r := rowData{m: m, k: k, n: n, a: unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), m*k)}
		off += m * k
		r.b[0] = unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), k*n)
		off = (off + k*n + 3) &^ 3
		h, mod, per, packets := r.checkLayout()
		p := checkRows{height: h, n: n, mod: mod, per: per, packets: packets,
			left: cert.left[:(h+packets)*k], base: cert.base[:h], weight: cert.weight[:3*h]}
		clear(p.left)
		clear(p.base)
		clear(p.weight)
		p.pack(&r)
		dst := cert.dst[:max(3*h, 2*((m+1)/2))*n]
		rows := h + packets
		if p.fallback {
			put(1)
			rows = (m + 1) / 2
			for j := range rows * k {
				x := int(r.a[j])
				if j+rows*k < len(r.a) {
					x += 4096 * int(r.a[j+rows*k])
				}
				cert.left[j] = float32(x)
			}
		} else {
			put(0)
		}
		for i := range rows {
			for col := range n {
				var sum float32
				for j := range k {
					sum += cert.left[i*k+j] * float32(r.b[0][j*n+col])
				}
				cert.prod[i*n+col] = sum
			}
		}
		var st checkStats
		var seen int64
		const bias = float32(1.5 * (1 << 23))
		if p.fallback {
			for i, z := range cert.prod[:rows*n] {
				high := float32(z/4096+bias) - bias
				dst[i], dst[i+rows*n] = z-high*4096, high
			}
		} else {
			for i, b := range p.base {
				lo := dst[i*n:][:n]
				mid := dst[(i+h)*n:][:n]
				hi := dst[(i+2*h)*n:][:n]
				u, v := float32(1)/float32(b), float32(1)/float32(b*b)
				for j, z := range cert.prod[i*n:][:n] {
					q := float32(float32(z*u)+bias) - bias
					s := float32(float32(z*v)+bias) - bias
					lo[j], mid[j], hi[j] = z-float32(b)*q, q-float32(b)*s, s
					if int(lo[j])+b*(int(mid[j])+b*int(hi[j])) != int(z) ||
						oddAbs(int(lo[j])) > b/2+4 || oddAbs(int(mid[j])) > b/2+4 {
						return
					}
				}
				seen += centerRow(lo, mid, hi, b)
			}
			for group := range packets {
				start, end := group*per, min(h, (group+1)*per)
				for col := range n {
					scale, d := 1, int(cert.prod[(h+group)*n+col])
					for i := start; i < end; i++ {
						d -= scale * (int(dst[i*n+col]) + mod*int(dst[(i+h)*n+col]))
						scale *= mod * mod
					}
					if d != 0 {
						p.peel(&r, dst, 0, start, end, col, d, &st)
					}
				}
			}
		}
		put(uint32(seen))
		put(uint32(seen >> 32))
		put(uint32(st.suspect))
		put(uint32(st.changed))
		put(uint32(st.dots))
		for _, x := range dst[:m*n] {
			put(math.Float32bits(x))
		}
		if !runCarry(&r, h) {
			return
		}
	}
	put(0x444e4521)
}
