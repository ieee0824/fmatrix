//go:build !armprobe

package indexpanel

import "testing"

// Real binary inputs for the equality example in docs/RELAY_COVER.md.
// The final two zero-donor rows force both prefix cuts, even at fee 1.
func TestRelaySharpPrefix(t *testing.T) {
	for _, price := range []int{1, 2, 5, 255, 21760} {
		m := 3*price + 256
		a := make([]int8, m*128)
		row := 0
		put := func(n, x, y, z int) {
			for range n {
				for j, v := range [...]int{x, y, z} {
					for bit := range 8 {
						a[row*128+16+8*j+bit] = int8(v >> bit & 1)
					}
				}
				row++
			}
		}
		put(price+1, 1, 1, 1)
		put(price, 2, 2, 1)
		put(1, 2, 3, 1)
		put(price, 3, 1, 1)
		for v := 4; v <= 255; v++ {
			put(1, v, v, 0)
		}
		put(1, 1, 2, 0)
		put(1, 2, 1, 0)
		rows, active, err := panelRows(a, m, 128)
		if err != nil || row != m {
			t.Fatal(price, row, err)
		}
		var s relayBuild
		var b shortBuilder
		for i, q := range []int{255, 255, 2} {
			s.groups[i], active = b.take(rows, active, 128, 16, ShortTrack)
			if len(s.groups[i].terms) != q {
				t.Fatal(price, i, len(s.groups[i].terms))
			}
		}
		s.drop = -1
		s.selectDrop(3)
		if active != (peelMask{}) || s.drop != 2 || s.events != 3*price+2 {
			t.Fatal("partition", price)
		}
		// IDs 1 of A and 0 of B are the alternative disjoint pair.
		got := 0
		for i, z := range s.groups[2].code {
			if z == s.zero {
				continue
			}
			if (s.groups[0].code[i] == 1) == (s.groups[1].code[i] == 0) {
				t.Fatal("alternative", i)
			}
			got++
		}
		if got-2*price != price+2 {
			t.Fatal("optimum", price)
		}
		d := s.groups[2].code
		live := relayRows(rows, d, s.zero)
		var selector relaySelector
		for j := range 2 {
			s.links[j], live = selector.take(live, s.groups[j].code, d, s.zero, 255, uint32(price), false)
		}
		if len(s.links[0].extra) != 1 || s.links[0].extra[0] != 0 || len(s.links[1].extra) != 0 ||
			s.events-len(live)-price != 1 {
			t.Fatal("greedy", price, len(live))
		}
		if price == 1 || price == 5 {
			mode := RelayProfit
			if price == 5 {
				mode = RelaySpace
			}
			p, err := PackRelay(a, m, 128, 16, mode)
			if err != nil || p.Groups() != 2 || int(p.data[relayHeader+3])+int(p.data[relayHeader+relayMeta+3]) != 1 {
				t.Fatal("packed", price, err)
			}
		}
	}
}
