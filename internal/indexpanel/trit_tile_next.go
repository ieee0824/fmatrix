//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

// TritPreferTile chooses between BookTile (true) and BookBasis (false).
// It expects m rows, d updates, logical table slots and the final term
// count, before adding headers or converting terms to bytes. Both choices
// retain the same stream. A separate direct packer for d == 0 can take
// precedence. This is a cost decision, never a substitute for validation.
//
// The model assumes ARMv6, 4-byte aligned A and a 2-byte aligned body.
// See docs/TRIT_SEARCH_SPARSE.md for the derivation and counterexamples.
func TritPreferTile(m, d, slots int, dual bool, terms int) bool {
	if uint(m-1) >= 4096 || uint(d) > 4096 || uint(slots-128) > 384 ||
		dual && slots > 256 || uint(terms) > uint(128*m) {
		return false
	}
	// A sufficient condition even if all final terms are positive and
	// the partial tile pays the maximum cost for every input position.
	if m >= 128 && terms <= m*(29+d) {
		return true
	}
	lo, hi := tritTileBounds(m, d, slots, dual, terms)
	// Midpoint of the feasible cost interval. A tie uses less scratch.
	return lo+hi > 0
}

// Number of instructions in the aligned Go 1.27 ARM clear for n > 0.
func tritTileClear(n int) int {
	if n < 4 {
		return 9 + 4*n
	}
	if n < 32 {
		return 17 + 4*(n/4+n%4)
	}
	return 26 + 4*(n/32+n%32/4+n%4)
}

// Bounds on the reference setup count of Basis minus Tile. No input,
// command or retained body bytes need to be read to compute these.
func tritTileBounds(m, d, slots int, dual bool, terms int) (int, int) {
	b := 0
	if dual {
		b = 1
	}
	r := m & 15
	full := m - r
	tiles := (m + 15) >> 4
	perRow := 87 - 7*b + 9*slots + 30*d
	perTile := 170 + (16-b)*slots + 24*d
	if e := slots - 128; e != 0 {
		perRow += 13 + tritTileClear(e)
		perTile += 5 + tritTileClear(4*e)
	}
	fixed := 337 + 2*b + m*perRow - tiles*perTile - 4602*(m>>4) - (14+5*b)*terms
	if terms >= 65536 {
		fixed -= 37
	}
	if r != 0 {
		fixed -= 121 + 1044*r
	}

	// Each hit consumes two terms, retaining the sign of the first.
	// Final negative terms and the tail's negative trits cannot vary
	// independently. Bound the two together before choosing a midpoint.
	v := d * (m - 2*tiles)
	u := min(terms, 128*r)
	l := max(0, terms-128*full)
	tailHits := min(d*min(r, terms), 128*r-u)
	fullHits := min(d*min(full, terms), max(0, 128*full-terms))
	lo := fixed + min(0, v) - (6+3*b)*u - 3*tailHits
	hi := fixed + max(0, v) + 3*d*min(m, terms) + 3*fullHits +
		13*(1-b)*terms - (9-3*b)*l
	return lo, hi
}
