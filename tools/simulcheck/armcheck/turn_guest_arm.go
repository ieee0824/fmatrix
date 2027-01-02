//go:build arm && armprobe && wavesprobe

package main

// Use exactly the host's move and byte expansion operations, with
// a scalar VFP inner loop. No plan construction on the guest.
var turnTable [256][2]float32

func guestTurn(dst []float32, left, right []byte, m, k, n int, inst []uint32, rule ladderRule) bool {
	for i := range 243 {
		var in [7]int
		for r, x := range tritTable[i] {
			in[r] = int(x)
		}
		a := rule.encode(in)
		turnTable[i] = [2]float32{float32(a[0]) * scaledUnit, float32(a[1]) * scaledUnit}
	}
	w := 2 * (n / 5)
	rem, through, rows := m, 0, 0
	for len(inst) > 0 {
		if len(inst) < 10 {
			return false
		}
		c := turnCall{begin: int(inst[0]), rows: int(inst[1]), at: int(inst[2]), d: int(inst[3]),
			lo: int(inst[4]), hi: int(inst[5]), old: int(inst[6]), offset: int(inst[7]), keep: int(inst[8]), add: inst[9] != 0}
		inst = inst[10:]
		if !c.add {
			if rows != 0 && through != k {
				return false
			}
			through, rows = 0, c.rows
			rem -= rows
		}
		if rem < 0 || rem != c.begin || rows != c.rows || rows < 1 || c.d < 1 || c.d > k-through || c.lo < 0 || c.hi > k || c.at < c.lo || c.at+c.d > c.hi {
			return false
		}
		through += c.d
		start := m*n - (m-rem)*w
		live := (c.hi - c.lo) * w
		safe := start
		if !c.add {
			safe += rows * w
		}
		if c.keep < 0 || c.offset < 0 || c.old < 0 || (c.old+c.keep)*w > safe || (c.offset+c.keep)*w > live || live+rows*c.d > start {
			return false
		}
		b := c.right(dst[:safe:safe], right, w, &turnTable)
		a := dst[live:][:rows*c.d]
		c.left(a, left, k)
		out := dst[start:][:rows*w]
		for i := range rows {
			for j := range w {
				var sum float32
				if c.add {
					sum = out[i*w+j]
				}
				for t := range c.d {
					sum += a[i*c.d+t] * b[t*w+j]
				}
				out[i*w+j] = sum
			}
		}
	}
	return rem == 0 && through == k
}
