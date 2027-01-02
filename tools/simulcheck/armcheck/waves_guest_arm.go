//go:build arm && armprobe && wavesprobe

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

var waveGuest struct {
	dst                  [4096]float32
	left                 [80000]byte
	right                [16000]byte
	fix                  roomRepair
	over, accept, repair bool
}

func guestWaves(out []float32, a, b []int8, m, k, n int, bands []uint32, unit int) bool {
	h, l := n/5, 2*(n/5)
	rule := ladderChoice(k, 2, false)
	board := waveBoard{m, l, m * n}
	cap := board.depth()
	if cap == 0 {
		return false
	}
	waveGuest.fix.init(k)
	left, right := waveGuest.left[:(m*k+4)/5], waveGuest.right[:k*h]
	for i := range left {
		var x [5]int8
		copy(x[:], a[5*i:])
		left[i] = tritCode(x[0], x[1], x[2], x[3], x[4])
	}
	for i := range k {
		for j := range h {
			r := b[i*n+j:]
			right[i*h+j] = tritCode(r[0], r[h], r[2*h], r[3*h], r[4*h])
		}
	}
	spare := m * (n - l)
	compact := out[spare:]

	rem := m
	if unit == -1 {
		if !guestTurn(out, left, right, m, k, n, bands, rule) {
			return false
		}
		rem, bands = 0, nil
	}
	for rem > 0 {
		rows, steps := rem, 0
		if unit > 0 {
			if len(bands) < 2 || k%unit != 0 {
				return false
			}
			rows, steps = int(bands[0]), int(bands[1])
			if rows <= 0 || rows > rem || steps < 1 || steps > k/unit {
				return false
			}
			bands = bands[2:]
		}
		rem -= rows
		start := spare + rem*l
		raw := compact[rem*l:][:rows*l]
		for at := 0; at < k; {
			d := waveChunk(k-at, cap, true)
			if unit > 0 {
				d = unit * (1 + ((k-at)/unit-1)/steps)
				steps--
			}
			if d*(rows+l) > start {
				return false
			}
			x, y := out[:rows*d], out[rows*d:][:d*l]
			for i := range rows {
				readRoomPanel(x[i*d:][:d], left, (rem+i)*k+at)
			}
			for j := range d {
				for col := range h {
					var u [7]int
					for r, z := range tritTable[right[(at+j)*h+col]] {
						u[r] = int(z)
					}
					pair := rule.encode(u)
					y[j*l+col] = float32(pair[0]) * scaledUnit
					y[j*l+col+h] = float32(pair[1]) * scaledUnit
				}
			}
			for i := range rows {
				for col := range l {
					var sum float32
					if at > 0 {
						sum = raw[i*l+col]
					}
					for z := range d {
						sum += x[i*d+z] * y[z*l+col]
					}
					raw[i*l+col] = sum
				}
			}
			at += d
		}
		if steps != 0 {
			return false
		}
	}
	if len(bands) != 0 {
		return false
	}
	for i := range m {
		weight := 0
		for z := range k {
			q := i*k + z
			if tritTable[left[q/5]][q%5] != 0 {
				weight++
			}
		}
		for col := range h {
			u, v := compact[i*l+col], compact[i*l+h+col]
			redo := !scaledFinite(u) || !scaledFinite(v)
			var ans [7]int
			if redo {
				waveGuest.over = true
			} else {
				ans = rule.recover([3]int{int(u * scaledBack), int(v * scaledBack)}, 0, weight,
					func(int) int { redo = true; return 0 })
			}
			if redo {
				waveGuest.repair = true
				var sum int64
				for z := range k {
					q := i*k + z
					sum += int64(tritTable[left[q/5]][q%5]) * waveGuest.fix.lookup[right[z*h+col]]
				}
				five := waveGuest.fix.restore(sum)
				copy(ans[:5], five[:])
			} else {
				waveGuest.accept = true
			}
			for j := range 5 {
				out[i*n+j*h+col] = float32(ans[j])
			}
		}
	}
	return true
}

// Reconstruct the two shorter-base totals by integer arithmetic
// from the VFP products. Retry the complete group on rejection.
func guestNorms(out []float32, a, b []int8, m, k, n int, wider bool) {
	v := normChoice(k, wider)
	h := n / 5
	q, g, r := v.digit.q, v.digit.g, v.base
	for row := range m {
		for col := range h {
			score, bound, s, t := 0, 0, 0, 0
			bad := false
			for piece := range v.parts {
				first, last := piece*k/v.parts, (piece+1)*k/v.parts
				var u, z float32
				weight := 0
				for i := first; i < last; i++ {
					if a[row*k+i] != 0 {
						weight++
					}
					var in [7]int
					for j := range 5 {
						in[j] = int(b[i*n+col+j*h])
					}
					pair := v.digit.encode(in)
					x := float32(a[row*k+i])
					u += x * (float32(pair[0]) * scaledUnit)
					z += x * (float32(pair[1]) * scaledUnit)
				}
				if !scaledFinite(u) || !scaledFinite(z) {
					waveGuest.over = true
					bad = true
					continue
				}
				l, h2 := int(u*scaledBack), int(z*scaledBack)
				low, _ := v.part(l, h2, 0)
				bound = max(bound, weight)
				for i := range 3 {
					score += low[i] * low[i]
				}
				s += l + (r-q)*((l-low[0])/q)
				t += h2 + (r-q)*((h2-low[1])/q)
			}
			if bad || score >= v.limit(bound, normRecoded) {
				waveGuest.repair = true
				for j := range 5 {
					sum := 0
					for i := range k {
						sum += int(a[row*k+i]) * int(b[i*n+col+j*h])
					}
					out[row*n+j*h+col] = float32(sum)
				}
				continue
			}
			waveGuest.accept = true
			x, u := centeredOdd(s, r), centeredOdd(t, r)
			aa, bb := (s-x)/r, (t-u)/r
			d := aa - g*bb
			w := centeredOdd(d, q)
			v2 := (w - d) / q
			for j, y := range [5]int{x, u, w, bb - g*v2, v2} {
				out[row*n+j*h+col] = float32(y)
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
	offset := 4
	for range count {
		hdr := (*[8]uint32)(unsafe.Pointer(&data[offset]))
		offset += 32
		mode, m, k, n := int(hdr[0]), int(hdr[1]), int(hdr[2]), int(hdr[3])
		if m < 1 || m > 512 || k < 1 || k > 8192 || n < 5 || n > 25 || n%5 != 0 || (mode == 0 || mode == 3 || mode == 4) && (k > 3072 || k*n/5 > len(waveGuest.right) || (m*k+4)/5 > len(waveGuest.left)) || m*n > len(waveGuest.dst) || offset+(m+n)*k > len(data) {
			return
		}
		a := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), m*k)
		offset += m * k
		b := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), n*k)
		offset = (offset + n*k + 3) &^ 3
		dst := waveGuest.dst[:m*n]
		for i := range dst {
			dst[i] = 99999
		}
		waveGuest.over, waveGuest.accept, waveGuest.repair = false, false, false
		var bands []uint32
		unit := 0
		if mode == 4 {
			if offset+4 > len(data) {
				return
			}
			calls := int(*(*uint32)(unsafe.Pointer(&data[offset])))
			offset += 4
			if calls < 1 || calls > (len(data)-offset)/40 {
				return
			}
			bands = unsafe.Slice((*uint32)(unsafe.Pointer(&data[offset])), calls*10)
			offset += 40 * calls
			unit = -1
		}
		if mode == 3 {
			if offset+8 > len(data) {
				return
			}
			head := (*[2]uint32)(unsafe.Pointer(&data[offset]))
			count := int(head[0])
			unit = int(head[1])
			offset += 8
			if count < 1 || count > m || unit < 1 || unit > k || offset+8*count > len(data) {
				return
			}
			bands = unsafe.Slice((*uint32)(unsafe.Pointer(&data[offset])), 2*count)
			offset += 8 * count
		}
		if mode == 1 || mode == 2 {
			guestNorms(dst, a, b, m, k, n, mode == 2)
		} else if !guestWaves(dst, a, b, m, k, n, bands, unit) {
			put(0xbad)
			return
		}
		if hdr[5] != 0 && !waveGuest.over || hdr[6] != 0 && !waveGuest.accept || hdr[7] != 0 && !waveGuest.repair {
			put(0xbad)
			return
		}
		for _, v := range dst {
			put(math.Float32bits(v))
		}
	}
	put(0x444e4521)
}
