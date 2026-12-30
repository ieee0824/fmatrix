//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import "testing"

func TestScan28Guard(t *testing.T) {
	page := mmPage(t)
	for _, end := range []bool{false, true} {
		for n := 64; n <= len(page); n += 64 {
			z := mmEdge[int8](page, n, end)
			clear(z)
			z[n-1] = 64
			if !scan28OK(z) || !nibble28OK(z) {
				t.Fatal(end, n)
			}
			z[n-1] = -64
			if scan28OK(z) || nibble28OK(z) {
				t.Fatal(end, n)
			}
		}
	}
}
