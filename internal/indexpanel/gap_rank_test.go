//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestGapRank(t *testing.T) {
	rng := rand.New(rand.NewPCG(75, 38))
	for q := 1; q <= 256; q++ {
		for _, off := range []int{0, 256 - q, rng.IntN(257 - q)} {
			var n [256]uint32
			for i := range q {
				n[off+i] = []uint32{0, 1, 255, 256, 300, 2048, uint32(rng.IntN(65000))}[rng.IntN(7)]
			}
			if q%7 == 0 {
				clear(n[:])
				n[off+q-1] = 65536
			}
			var mapID [256]byte
			gapRank(&mapID, &n, q, off)
			for k, v := range mapID {
				rank := k
				if k >= off && k < off+q {
					rank = off
					for i := off; i < off+q; i++ {
						if n[i] > n[k] || n[i] == n[k] && i < k {
							rank++
						}
					}
				}
				if rank != int(v) {
					t.Fatal("rank", q, off, k, v, rank)
				}
			}
		}
	}
}

func TestGapRankedProduct(t *testing.T) {
	rng := rand.New(rand.NewPCG(75, 42))
	var added, slack, events bool
	for trial := range 96 {
		m := 257 + rng.IntN(2048)
		if trial == 95 {
			m = 65536
		}
		a, b := make([]int8, m*128), make([]int8, 128*4)
		for j := range b {
			b[j] = int8(rng.Uint32())
		}
		var s relayBuild
		s.drop = 9
		for j := range 10 {
			q := 1 + rng.IntN(256)
			if j == 9 {
				q = 17
			}
			g := peelTable{terms: make([]peelMask, q), code: make([]byte, m)}
			for key := range q {
				g.terms[key][j/4] = uint32(key) << (8 * (j % 4))
			}
			for i := range m {
				x := rng.IntN(q)
				if i < q {
					x = i
				} else if j == 9 && i%3 != 0 {
					x = 0
				} else if j == trial%9 && i%4 != 3 {
					x = q - 1
				}
				if j == 9 && x != 0 {
					s.events++
				}
				g.code[i] = byte(x)
				for bit := range 8 {
					a[i*128+8*j+bit] = int8(x >> bit & 1)
				}
			}
			s.groups[j] = g
		}
		s.allocate(10, make([]peelMask, m), RelayProfit)
		events = events || s.events > 0
		book, err := s.emit(10, m, 128)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 9 {
			added = added || book.data[relayHeader+relayMeta*i+3] > 0
			slack = slack || book.data[relayHeader+relayMeta*i+2] > 0
		}
		want := relayDirect(a, b, m, 128)
		gapOrder(book)
		stream, err := nineConvert(book, NinePipe)
		if err != nil {
			t.Fatal(err)
		}
		for kind := GapFront; kind <= GapAuto; kind++ {
			cp := *stream
			cp.relay.data = slices.Clone(stream.relay.data)
			p, err := gapConvert(&cp, kind)
			if err != nil {
				t.Fatal(err)
			}
			dst := make([]int32, 4*m)
			if p.Mul4(dst, b, make([]uint32, p.WorkLen4())) != nil || !slices.Equal(dst, want) {
				t.Fatal("relabel", trial, kind)
			}
		}
	}
	if !added || !slack || !events {
		t.Fatal("missing coverage")
	}
	if _, err := PackGap(make([]int8, 128), 1, 128, 16, GapMiddle, true); err != ErrShape {
		t.Fatal("shape")
	}
	if _, err := PackGap(nil, 1, 128, 16, GapAuto+1, true); err != ErrShape {
		t.Fatal("place")
	}
}
