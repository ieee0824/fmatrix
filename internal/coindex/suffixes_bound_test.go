package coindex

import (
	"math/bits"
	"testing"
)

// Build a witness for every number of active source bytes. Each core
// reveals seven common bits plus x or y. The neighbouring half-bytes
// expose x and y, respectively, after subtracting common bits (XOR).
// Use distinct nonzero masks even inside different cores.
func TestByteBoundarySharp(t *testing.T) {
	const m = 257
	var taken [128]bool
	var extra [2]int
	var ids [128]byte
	var masks []int
	more := func(h, n int) {
		h %= 2
		for range n {
			masks = append(masks, (128<<h)|extra[h])
			extra[h]++
		}
	}
	for core := range 8 {
		span := []int{0}
		var inside [128]bool
		inside[0] = true
		for x := 1; x < 128 && len(span) < 128; x++ {
			if taken[x] || inside[x] {
				continue
			}
			masks = append(masks, x)
			taken[x] = true
			for _, u := range span {
				inside[u^x] = true
				span = append(span, u^x)
			}
		}
		if len(span) != 128 {
			t.Fatal("no unused basis")
		}
		more(core, 1)
		more(core, 4)
		more(core+1, 4)
	}
	if len(masks) != 128 {
		t.Fatal(len(masks))
	}
	var used [512]bool
	packed := make([]byte, 16*m)
	for j, mask := range masks {
		if mask == 0 || used[mask] {
			t.Fatal("duplicate or zero")
		}
		used[mask] = true
		ids[j] = byte(j)
		for i := range m {
			packed[(j/8)*m+i] |= byte(bits.OnesCount(uint(mask&i))&1) << (j & 7)
		}
	}
	for j := range 15 {
		seen := map[uint16]bool{}
		for i := range m {
			seen[uint16(packed[j*m+i])|uint16(packed[(j+1)*m+i])<<8] = true
		}
		if len(seen) != m {
			t.Fatal(j, len(seen))
		}
	}
	for n := 1; n <= 16; n++ {
		for _, step := range []int{1, 8} {
			p, ok := PlanSuffixes(packed[:n*m], m, ids[:n*8], step, false)
			want := n
			if step == 1 {
				want = n/2 + 1
			}
			if !ok || p.Count != want {
				t.Fatal("bytes,step,got,want", n, step, p.Count, want)
			}
		}
	}
}
