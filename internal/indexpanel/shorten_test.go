//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func checkShort(t *testing.T, s *shortBuilder, parents int, ids, letters []byte, k, start, width int, mask byte) {
	t.Helper()
	rows := make([]peelMask, len(ids))
	var active peelMask
	for b := range min(width, 8) {
		if mask>>b&1 != 0 {
			active.set((start + b) % k)
		}
	}
	for i, v := range letters {
		for b := range 8 {
			if v>>b&1 != 0 {
				rows[i].set((start + b) % k)
			}
		}
	}
	want := make([]byte, len(ids))
	var first []uint16
	var size, d int
	for d = width; d >= 0; d-- {
		key := map[uint16]byte{}
		first = first[:0]
		for i, p := range ids {
			x := uint16(p)<<8 | uint16(letters[i]&mask&byte((1<<d)-1))
			id, ok := key[x]
			if !ok {
				id = byte(len(key))
				first = append(first, uint16(i))
				key[x] = id
				if len(key) > 256 {
					break
				}
			}
			want[i] = id
		}
		size = len(key)
		if size <= 256 {
			break
		}
	}
	got := slices.Clone(ids)
	q, n := s.scan(rows, got, parents, shortRead(k, start, width, active))
	if q != size || d != n || !slices.Equal(got, want) || !slices.Equal(first, s.row[:q]) {
		t.Fatalf("k=%d start=%d width=%d #rows=%d parents=%d q=%d/%d d=%d/%d codes=%t representatives=%t",
			k, start, width, len(ids), parents, q, size, n, d, slices.Equal(got, want), slices.Equal(first, s.row[:q]))
	}
}

func TestShortLateSplit(t *testing.T) {
	if n := unsafe.Sizeof(shortTables{}); n != 4096 {
		t.Fatal(n)
	}
	var s shortBuilder
	ids := make([]byte, 255)
	for i := range ids {
		ids[i] = byte(i)
	}
	for _, v := range []struct {
		p, x []byte
		want int
	}{
		{[]byte{0, 1}, []byte{128, 128}, 7},
		{[]byte{0, 1, 0, 1}, []byte{128, 128, 1, 1}, 0},
		{[]byte{0, 0}, []byte{1, 6}, 1},
		{[]byte{0, 0}, []byte{3, 4}, 2},
	} {
		seq := append(slices.Clone(ids), v.p...)
		letters := append(make([]byte, 255), v.x...)
		checkShort(t, &s, 255, seq, letters, 128, 126, 8, 255)
		if s.steps != 8-v.want {
			t.Fatal(s.steps, v.want)
		}
	}
	// 255 spill values fit beside a primary whose head word is zero.
	x := make([]byte, 65536)
	for i := range x {
		x[i] = byte(i)
	}
	checkShort(t, &s, 1, make([]byte, len(x)), x, 8, 7, 8, 255)
	// The last representative is row 65535.
	clear(x)
	x[len(x)-1] = 1
	checkShort(t, &s, 1, make([]byte, len(x)), x, 24, 20, 8, 255)
}

func TestShortEveryWindow(t *testing.T) {
	g := rand.New(rand.NewPCG(69, 1))
	var s shortBuilder
	for k := 8; k <= 128; k += 8 {
		for j := range k {
			p := 1 + g.IntN(256)
			n := 257 + g.IntN(1600)
			ids, x := make([]byte, n), make([]byte, n)
			h := 0
			for i := range ids {
				if h == 0 || h < p && (p-h == n-i || g.IntN(6) == 0) {
					ids[i] = byte(h)
					h++
				} else {
					ids[i] = byte(g.IntN(h))
				}
				x[i] = byte(g.Uint32())
			}
			checkShort(t, &s, p, ids, x, k, j, 1+g.IntN(8), byte(g.Uint32()))
		}
	}
}
