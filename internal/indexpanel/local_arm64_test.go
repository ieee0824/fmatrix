//go:build !purego && !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestQuotaVectorOccupancies(t *testing.T) {
	buf := make([]byte, 0, 16*4096)
	check := func() {
		if len(buf) == 0 {
			return
		}
		m := len(buf) / 16
		p, err := PackQuotaLocal(buf, m, 128, 16)
		q, other := PackQuotaVector(buf, m, 128, 16)
		if err != nil || other != nil || !slices.Equal(p.words, q.words) {
			t.Fatal("occupancy encoding", err, other)
		}
		buf = buf[:0]
	}
	occupancies(t, func(row *[16]byte, _ int) {
		buf = append(buf, row[:]...)
		if len(buf) == cap(buf) {
			check()
		}
	})
	check()
}

func TestQuotaVector(t *testing.T) {
	for _, m := range []int{1, 2, 7, 32, 129, 1025, 65536} {
		raw := append([]byte{0}, quotaColumns(m)...)
		p, err := PackQuotaLocal(raw[1:], m, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		q, err := PackQuotaVector(raw[1:], m, 128, 16)
		if err != nil {
			t.Fatal(m, err)
		}
		if !slices.Equal(p.words, q.words) {
			for i, x := range p.words {
				if x != q.words[i] {
					start := i / 3
					t.Fatalf("row %v word %d got %x want %x", raw[1+start*16:1+start*16+16], i, q.words[start*3:start*3+3], p.words[start*3:start*3+3])
				}
			}
		}
	}
	for i := range 16 {
		for _, value := range []byte{128, 255, 0} {
			c := quotaColumns(2)
			c[i+16] = value
			if i == 0 && value == 0 {
				c[16] = c[17]
			}
			if _, err := PackQuotaVector(c, 2, 128, 16); err != ErrShape {
				t.Fatal("accepted", i, value)
			}
		}
	}
}
