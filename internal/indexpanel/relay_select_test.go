//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

// Independent, unrestricted map counts. Use explicit lexicographic
// comparisons so the packed integer ordering is also under test.
func relayRef(host, drop []byte, zero byte, q, price int, reuse bool) (out relayLinks, left []uint32) {
	var hist [256]map[byte]int
	for i, x := range host {
		if hist[x] == nil {
			hist[x] = map[byte]int{}
		}
		hist[x][drop[i]]++
	}
	var active []uint16
	for x, entries := range hist {
		for z, n := range entries {
			if n <= price || z == zero {
				continue
			}
			pair := uint16(x) | uint16(z)<<8
			if reuse && len(entries) == 1 {
				out.rewrite = append(out.rewrite, pair)
			} else {
				active = append(active, pair)
			}
		}
	}
	freq := func(u uint16) int { return hist[byte(u)][byte(u>>8)] }
	slices.SortFunc(active, func(a, b uint16) int {
		if freq(a) != freq(b) {
			return freq(b) - freq(a)
		}
		if byte(a) != byte(b) {
			return int(byte(a)) - int(byte(b))
		}
		return int(a) - int(b)
	})
	out.extra = active[:min(len(active), 256-q)]
	replace := map[uint16]byte{}
	for i, p := range out.extra {
		replace[p] = byte(q + i)
	}
	for _, p := range out.rewrite {
		replace[p] = byte(p)
	}
	for i, x := range host {
		if a, ok := replace[uint16(x)|uint16(drop[i])<<8]; ok {
			host[i], drop[i] = a, zero
		}
		if drop[i] != zero {
			left = append(left, uint32(i))
		}
	}
	return out, left
}

func TestRelaySelector(t *testing.T) {
	var s relaySelector
	if unsafe.Sizeof(s) != 3840 {
		t.Fatal("selection workspace")
	}
	g := rand.New(rand.NewPCG(72, 65))
	for trial := range 2400 {
		m := 1 + g.IntN(480)
		q := 1 + g.IntN(256)
		n := 1 + g.IntN(256)
		if trial < 8 {
			q = []int{1, 2, 3, 64, 128, 254, 255, 256}[trial]
			n = 256
			m = 65536
		}
		zero := byte(g.IntN(n))
		host, drop := make([]byte, m), make([]byte, m)
		for i := range host {
			host[i] = byte(g.IntN(q))
			drop[i] = byte(g.IntN(n))
		}
		for j := 0; j < 3; j++ {
			price := (trial + j) % 6
			reuse := (trial+j)%2 == 0
			keep := slices.Clone(host)
			d := slices.Clone(drop)
			want, remaining := relayRef(keep, d, zero, q, price, reuse)
			rows := relayRows(make([]peelMask, m), drop, zero)
			got, left := s.take(rows, host, drop, zero, q, uint32(price), reuse)
			if !slices.Equal(got.extra, want.extra) || !slices.Equal(got.rewrite, want.rewrite) ||
				!slices.Equal(keep, host) || !slices.Equal(d, drop) || len(left) != len(remaining) {
				t.Fatal(trial, j, q, n, zero, price, reuse, len(got.extra), len(want.extra))
			}
			for i, idx := range remaining {
				if left[i][0] != idx {
					t.Fatal("lost row", trial, i)
				}
			}
			// Next host has fresh original IDs and the same remaining rows.
			q = 1 + g.IntN(256)
			for i := range host {
				host[i] = byte(g.IntN(q))
			}
		}
	}
}

func TestRelaySelectorExtremes(t *testing.T) {
	var s relaySelector
	if relayScore(65536, 0, 0) != ^uint32(0) || relayScore(1, 255, 255) != 0 {
		t.Fatal("score endpoints")
	}
	const m = 65536
	a, d := make([]byte, m), make([]byte, m)
	for i := range d {
		d[i] = 255
	}
	space := make([]peelMask, m)
	links, left := s.take(relayRows(space, d, 1), a, d, 1, 255, 5, false)
	if len(left) != 0 || !slices.Equal(links.extra, []uint16{0xff00}) {
		t.Fatal("count 65536")
	}
	for i := range a {
		if a[i] != 255 || d[i] != 1 {
			t.Fatal("maximum ID")
		}
	}
	// A single row already assigned elsewhere must veto an overwrite.
	d = []byte{0, 3, 3, 3}
	a = []byte{255, 255, 255, 255}
	links, left = s.take(relayRows(space, d, 0), a, d, 0, 256, 1, true)
	if len(links.rewrite) != 0 || len(links.extra) != 0 || len(left) != 3 {
		t.Fatal("double assignment")
	}
	d[0] = 3
	links, left = s.take(relayRows(space, d, 0), a, d, 0, 256, 1, true)
	if !slices.Equal(links.rewrite, []uint16{0x03ff}) || len(left) != 0 {
		t.Fatal("in-place")
	}
}
