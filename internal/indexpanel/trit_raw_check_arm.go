//go:build arm.6 && armprobe && tritprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

const tritRawGuard int32 = 0x7135cdea

var tritRawChecked bool

// CheckTritRawARM covers every entry on both sides, and shorter mixes
// where the two skip bytes are not complementary.
func CheckTritRawARM() bool {
	if tritRawChecked {
		return true
	}
	var storage [130]uint32
	storage[0], storage[129] = 0xc85c146a, 0x63e57ad4
	b := (*[128][4]int8)(unsafe.Pointer(&storage[1]))
	for j := range b {
		b[j] = [4]int8{-128, 127, int8(j*197 + 35), int8(21 - j*59)}
	}
	saved := storage
	// Every column occurs exactly once. The first is 127. Form the
	// oracle as prefix[u+v]-2*prefix[u] in natural lane order.
	var order [128]byte
	var prefix [129][4]int32
	for i := range order {
		j := (37*i + 127) & 127
		order[i] = byte(j)
		for lane, value := range b[j] {
			prefix[i+1][lane] = prefix[i][lane] + int32(value)
		}
	}
	extra := [...][2]int{{0, 0}, {0, 1}, {1, 0}, {1, 1}, {0, 127},
		{127, 0}, {1, 126}, {126, 1}, {17, 6}, {4, 23}, {0, 0}}
	const m = 129 + len(extra)
	var src [130*m + 2]byte
	var got, want [4*m + 2]int32
	for i := range got {
		got[i], want[i] = tritRawGuard, tritRawGuard
	}
	p := 1
	for i := 0; i < m; i++ {
		u, v := i, 128-i
		if i >= 129 {
			u, v = extra[i-129][0], extra[i-129][1]
		}
		src[p], src[p+1] = byte(128-u), byte(128-v)
		p += 2
		p += copy(src[p:], order[:u+v])
		for lane := 0; lane < 4; lane++ {
			want[1+4*i+lane] = prefix[u+v][lane] - 2*prefix[u][lane]
		}
	}
	before := src
	tritRawARM(&got[1], &b[0][0], &src[1], m)
	if got != want || storage != saved || src != before {
		return false
	}
	// A valid empty row precedes a bad header. Neither the invalid row
	// nor any subsequent row may be written, even for a bad second skip.
	for _, bad := range []byte{129, 255} {
		for side := 0; side < 2; side++ {
			record := [6]byte{128, 128, 0, 0, 128, 128}
			record[2+side] = bad
			original := record
			var out, expected [14]int32
			for j := range out {
				out[j], expected[j] = tritRawGuard, tritRawGuard
			}
			clear(expected[1:5])
			tritRawARM(&out[1], &b[0][0], &record[0], 3)
			if out != expected || record != original || storage != saved {
				return false
			}
		}
	}
	tritRawChecked = true
	return true
}
