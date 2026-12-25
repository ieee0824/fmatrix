//go:build armprobe || chainbench

package blockdot

import (
	"slices"
	"testing"
)

func TestEntryDescriptors(t *testing.T) {
	for _, plain := range []bool{false, true} {
		seen := make(map[uint32]bool)
		for c := 0; c <= sliceSlots/8; c++ {
			if plain && c > 0 {
				break
			}
			last := sliceSlots - 8*c
			if !plain {
				last = min(last, 116)
			}
			for n := 0; n <= last; n++ {
				tag := entryCode(c, n, plain)
				if seen[tag] || entrySplit(int(tag), plain) != c<<16|n || tag&(denseFlag|mixedFlag) != 0 {
					t.Fatal("collision", plain, c, n, tag)
				}
				seen[tag] = true
				if tag == 0 {
					if n+c != 0 {
						t.Fatal("empty")
					}
					continue
				}
				count := int(tag)
				processed := 0
				if !plain {
					count -= 1024
					for count > 0 {
						processed += 8
						count -= 1024
					}
					if processed != 8*c {
						t.Fatal("prefix", tag, c, n)
					}
					if count == 0 {
						if n != 0 {
							t.Fatal("missing suffix")
						}
						continue
					}
				}
				offset := count & 63
				if plain {
					offset = (count & 127) - 1
				}
				if offset%9 != 0 || offset < 0 || offset > 63 {
					t.Fatal("invalid dispatch", tag, offset)
				}
				processed -= offset / 9
				for {
					processed += 8
					if plain {
						count -= 128
						if count < 0 {
							break
						}
					} else {
						count += 64
						if count >= 0 {
							break
						}
					}
				}
				if processed != 8*c+n {
					t.Fatal("wrong number of loads", c, n, tag, processed)
				}
			}
		}
	}
}

func TestEntryMetadata(t *testing.T) {
	for _, k := range []int{512, 8192, 8192 + 4, 24576} {
		for _, tail := range []int{0, 1, 4, 7, 8, 13, 17} {
			a := pairsOfOctets(k, 2, tail)
			for _, mode := range []int{Words8, Walk8} {
				q, err := PackOctets4(a, 64, k, mode)
				if err != nil {
					t.Fatal(err)
				}
				groups := func() [4]int {
					x, y, z, w := q.OctetCounts()
					return [4]int{x, y, z, w}
				}
				z, h := groups(), q.EntryCounts()
				memory, sparse := q.Bytes(), slices.Clone(q.p.sparse)
				q.convertEntries(mode == Words8)
				if q.Bytes() != memory || !slices.Equal(sparse, q.p.sparse) || z != groups() || h != q.EntryCounts() {
					t.Fatal("changed stream or counts", mode, k, tail)
				}
			}
		}
	}
}
