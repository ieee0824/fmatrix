//go:build arm && armprobe && leanprobe

package main

import (
	"fmatrix/internal/tritmeta"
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

// Static storage replaces the host allocator. Panel expansion, prefix
// decoding and five-output repair are the same code as on the host.
type leanTable struct{ xy [256][2]float32 }
type leanPlan struct {
	groups, k, n int
	left         []byte
	repair       *roomRepair
}

var lg struct {
	storage tritmeta.Fixed
	column  leanColumnBlock
	p       leanPlan
	tab     leanTable
	left    [18000]byte
	fix     roomRepair
	good    [20]int32
	dst     [540]float32
}

func run() {
	put(0x324d4953)
	vfp()
	tritTable, pairedTable = rowTables()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	off := 4
	for range count {
		hdr := (*[11]uint32)(unsafe.Pointer(&data[off]))
		off += 44
		m, k, n, parts := int(hdr[0]), int(hdr[1]), int(hdr[2]), int(hdr[7])
		if m < 5 || m > 27 || k < 1 || k > 3072 || n < 5 || n > 20 || n%5 != 0 || k*n < 70 || parts < 1 || parts > m || off+parts*8+m*k+k*n/5 > len(data) {
			return
		}
		cuts := unsafe.Slice((*uint32)(unsafe.Pointer(&data[off])), 2*parts)
		off += 8 * parts
		a := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), m*k)
		off += m * k
		b := leanSource{data: data[off:][:k*n/5]}
		off = (off + k*n/5 + 3) &^ 3
		var safe bool
		mode, prefix := int(hdr[8]), int(hdr[9])
		if prefix < 14 || prefix > len(b.data) || prefix > len(b.head) {
			return
		}
		limit := min(k, ladderChoice(k, 2, false).q-129)
		support := 0
		switch mode {
		case 0:
			safe = b.decodeBit()
		case 1:
			p := lg.storage.Init(prefix, k+1)
			b.prefix = prefix
			support = p.Unpack(b.head[:], b.data)
			if p.Label(b.data) != support {
				return
			}
			for i := range prefix {
				if p.At(b.data, i) != b.head[i] {
					return
				}
			}
		case 2:
			p := &lg.column
			p.plan = lg.storage.InitMaximum(prefix, k)
			p.first, p.stride = (k-5*prefix)*(n/5), n/5
			if p.first < prefix {
				return
			}
			support = p.read(&b)
		default:
			return
		}
		if mode != 0 {
			if support != int(hdr[10]) {
				put(0xbad)
				return
			}
			safe = support <= limit
		}
		if safe != (hdr[3] != 0) {
			put(0xbad)
			return
		}
		v := ladderChoice(k, 2, !safe)
		bound := k
		if safe {
			bound = limit
			if mode != 0 {
				bound = support
			}
		}
		p := &lg.p
		p.groups, p.k, p.n = m/5, k, n
		p.repair = &lg.fix
		p.repair.init(k)
		p.left = lg.left[:(m*k+4)/5]
		for j := range p.groups {
			for u := range k {
				x := a[j*5*k+u:]
				p.left[j*k+u] = tritCode(x[0], x[k], x[2*k], x[3*k], x[4*k])
			}
		}
		for i := p.groups * k; i < len(p.left); i++ {
			var x [5]int8
			copy(x[:], a[5*i:])
			p.left[i] = tritCode(x[0], x[1], x[2], x[3], x[4])
		}
		for i, r := range tritTable {
			var x [7]int
			for j, z := range r {
				x[j] = int(z)
			}
			pair := v.encode(x)
			lg.tab.xy[i] = [2]float32{float32(pair[0]) * scaledUnit, float32(pair[1]) * scaledUnit}
		}
		dst := lg.dst[:m*n]
		for i := range dst {
			dst[i] = 99999
		}
		rem := 2*p.groups + m%5
		top := (m - rem) * n
		for part := range parts {
			rows, calls := int(cuts[2*part]), int(cuts[2*part+1])
			if rows < 1 || rows > rem || calls < 1 || calls > k {
				return
			}
			rem -= rows
			lo := top + rem*n
			raw := dst[lo:][:rows*n]
			for step, at := 0, 0; step < calls; step++ {
				d := 1 + (k-at-1)/(calls-step)
				if d*(rows+n) > lo {
					return
				}
				left, right := dst[:rows*d], dst[rows*d:][:d*n]
				p.panel(left, &lg.tab, rem, rows, at, d)
				b.read(right, at*(n/5))
				for row := range rows {
					for col := range n {
						var sum float32
						if at > 0 {
							sum = raw[row*n+col]
						}
						for i := range d {
							sum += left[row*d+i] * right[i*n+col]
						}
						raw[row*n+col] = sum
					}
				}
				at += d
			}
		}
		if rem != 0 {
			return
		}
		over, accept, redo := false, false, 0
		for i := range p.groups {
			out := dst[i*5*n:][:5*n]
			src := dst[top+i*2*n:][:2*n]
			for j := range n {
				x, y := src[j], src[n+j]
				failed := !scaledFinite(x) || !scaledFinite(y)
				if failed {
					over = true
				}
				var z [7]int
				if !failed {
					z = v.recover([3]int{int(x * scaledBack), int(y * scaledBack)}, 0, bound, func(int) int { failed = true; return 0 })
				}
				lg.good[j] = 0
				if !failed {
					lg.good[j] = 1
					accept = true
				}
				for q := range 5 {
					out[q*n+j] = float32(z[q])
				}
			}
			redo += p.fix(&b, i, out, lg.good[:n])
		}
		if hdr[4] != 0 && !over || hdr[5] != 0 && !accept || hdr[6] != 0 && redo == 0 {
			put(0xbad)
			return
		}
		for _, z := range dst {
			put(math.Float32bits(z))
		}
	}
	put(0x444e4521)
}
