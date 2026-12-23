package worddot

import (
	"math"
	"slices"
	"testing"
)

func TestMaskStorage(t *testing.T) {
	for _, w := range []int{1, 2, 4} {
		for _, g := range []int{1, 4, 8} {
			for _, k := range []int{1, 7, 8, 9, 128, 257, 1025, 4111} {
				const m = 5
				a, _ := sample(w, m, k, 2)
				clear(a[:k])
				for i := k; i < 2*k; i++ {
					a[i] = int8(-1 << (w - 1))
				}
				var prev int
				for _, mini := range []bool{false, true} {
					p, err := PackMasks(a, m, k, w, g, mini)
					if err != nil {
						t.Fatal(err)
					}
					terms, parts := p.Counts()
					if terms > m*k || (mini && terms > prev) || p.WorkLen() > 4096 ||
						p.Bytes() != 2*terms+4*parts+4*m*((k+p.span-1)/p.span) {
						t.Fatal(w, g, k, mini)
					}
					prev = terms
					// Reconstruct without reading the original weights.
					b := make([]int8, m*k)
					var at, part int
					for ix, last := range p.ends {
						base := (ix%m)*k + (ix/m)*p.span
						for ; part < int(last); part++ {
							item := p.cuts[part]
							count := int(item & 65535)
							if count < 1 || count > 257 {
								t.Fatal("chunk size", count)
							}
							var low, high int
							// The range depends on final digits, not the
							// individual terms that may cancel.
							blockValues := make(map[int]int)
							for _, v := range p.items[at : at+count] {
								weight := int(int16(v) >> 12)
								addr := int(v & 4095)
								if addr >= p.WorkLen() || weight == 0 {
									t.Fatal(v)
								}
								if g == 1 {
									blockValues[addr] += weight
									continue
								}
								for h := range g {
									if addr&(1<<h) != 0 {
										blockValues[(addr>>g)*g+h] += weight
									}
								}
							}
							for pos, v := range blockValues {
								if v == 0 || b[base+pos] != 0 {
									t.Fatal("empty or repeated position")
								}
								b[base+pos] = int8(v)
								low += min(-128*v, 127*v)
								high += max(-128*v, 127*v)
							}
							if int(item>>16) != -low || high-low > 65535 {
								t.Fatal(low, high, item)
							}
							at += count
						}
					}
					if !slices.Equal(a, b) || at != terms || part != parts {
						t.Fatal("round trip", w, g, k)
					}
				}
			}
		}
	}
}

func TestMaskErrors(t *testing.T) {
	for _, tc := range []struct {
		v    int8
		w, g int
		err  error
	}{{0, 3, 4, ErrWidth}, {1, 1, 4, ErrValue}, {-3, 2, 1, ErrValue}, {8, 4, 8, ErrValue}, {-9, 4, 4, ErrValue}, {0, 1, 2, ErrLayout}} {
		if _, err := PackMasks([]int8{tc.v}, 1, 1, tc.w, tc.g, true); err != tc.err {
			t.Fatal(tc, err)
		}
	}
	if _, err := PackMasks(nil, math.MaxInt32, 5, 1, 8, false); err != ErrShape {
		t.Fatal(err)
	}
}

func TestQuadStats(t *testing.T) {
	for code := range 65536 {
		var row [4]int8
		var mass, pos int
		var set uint16
		for j := range row {
			v := signedNibble(uint16(code) >> (4 * j))
			row[j] = v
			mass += max(int(v), -int(v))
			pos += max(0, int(v))
			set |= digitMask(v)
		}
		if m, p, s := quadStats(quad(row[:])); m != mass || p != pos || s != set {
			t.Fatal(code, m, p, s, mass, pos, set)
		}
	}
}
