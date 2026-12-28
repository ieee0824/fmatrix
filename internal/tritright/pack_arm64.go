//go:build !purego

package tritright

// A halfword load groups two adjacent columns. Place every even byte
// before every odd byte for one contiguous pair of eight-element vectors.
var wideEvenOdd = [16]byte{0, 2, 4, 6, 8, 10, 12, 14, 1, 3, 5, 7, 9, 11, 13, 15}

//go:noescape
func wideRight4NEON(dst, b *int8, blocks int)

//go:noescape
func wideRight6NEON(dst, b *int8, blocks int, order *byte)

//go:noescape
func wideRight8NEON(dst, b *int8, blocks int, order *byte)

// The caller has checked lengths and k is a positive multiple of 128.
func pack(dst, b []int8, k, n int) {
	switch n {
	case 4:
		wideRight4NEON(&dst[0], &b[0], k/128)
	case 6:
		wideRight6NEON(&dst[0], &b[0], k/64, &wideEvenOdd[0])
	case 8:
		wideRight8NEON(&dst[0], &b[0], k/64, &wideEvenOdd[0])
	}
}
