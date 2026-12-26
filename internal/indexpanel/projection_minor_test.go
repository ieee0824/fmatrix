//go:build !armprobe

package indexpanel

import "testing"

// A genuinely independent final direction disappears in the proposal
// field. Checking only the proposed residues would accept rank 21.
func TestProjectionVanishingMinor(t *testing.T) {
	// Solve Ux=e0 for a unit lower triangular U with the odd bands set.
	// The six marked x's sum to -1+8+55+377+987+6765 = 8191.
	// Appending e0 as a column and their indicator as a row gives a
	// determinant of -8191. Include complements to keep all degrees fixed.
	var a [23][22]bool
	for i := range 21 {
		for j := 0; j <= i; j++ {
			a[i+1][j] = i == j || (i-j)%2 == 1
		}
		a[i+1][21] = i == 0
	}
	for _, j := range []int{1, 6, 10, 14, 16, 20} {
		a[22][j] = true
	}
	var cols []byte
	c := smallChart{}
	for j := range 44 {
		c.active = append(c.active, byte(j))
		c.first[j] = j%2 == 0
	}
	for _, row := range a {
		for j, x := range row {
			v := byte(2 * j)
			if x {
				v++
			}
			cols = append(cols, v)
		}
		if !c.extend(cols[len(cols)-22:]) {
			t.Fatal("unexpected rank cutoff")
		}
	}
	if c.q != 21 {
		t.Fatal(c.q)
	}
	verifySmall(t, cols, 44, 22, false)
	p, ok, err := PackVerifiedProjection(cols, len(a), 44, 22, 3, false)
	if err != nil || ok || p.Dimension() != 22 {
		t.Fatal(err, ok)
	}
}
