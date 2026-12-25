//go:build armprobe || chainbench

package blockdot

import "testing"

func TestPartialByteCap(t *testing.T) {
	// One shared octet would cut the transfer proxy from 16 to 12,
	// but two dense rows need only 40 B. The dictionary would occupy
	// 28 + 2 + 4 + 16 = 50 B, including its one temporary vector.
	a := make([]int8, 32)
	for i := range a {
		a[i] = 1
	}
	q, err := PackPartialDict4(a, 2, 16)
	if err != nil || q.Classes() != 0 || q.Bytes() != 40 || q.DensePairs() != 16 {
		t.Fatal("byte cap", q, err)
	}
	cs, _ := findIncidences(a, 2, 16)
	if _, gain := selectPartial(cs, 2, partialLimit); gain != 4 {
		t.Fatal("expected a positive gain", gain)
	}
}

func TestPartialEventWidth(t *testing.T) {
	// Every class is present in row zero. Subsequent bits of its ID
	// select a distinct row subset among the next 14 rows.
	q := PartialDict4{m: 15}
	dict := make([]incidenceClass, partialLimit)
	tmp := make([]int32, 4*len(dict))
	want := make([]int32, 4*q.m)
	for id := range dict {
		rows := []uint16{0}
		for i := range 14 {
			if id>>i&1 != 0 {
				rows = append(rows, uint16(i+1))
			}
		}
		for lane := range 4 {
			tmp[4*id+lane] = int32(id + lane)
			for _, row := range rows {
				want[4*int(row)+lane] += int32(id + lane)
			}
		}
		dict[id].rows = rows
	}
	q.schedule(dict)
	if q.counts[0] != partialLimit {
		t.Fatal("maximum row count", q.counts[0])
	}
	got := make([]int32, len(want))
	q.restore(got, tmp)
	for i, v := range want {
		if got[i] != v {
			t.Fatal(i, v, got[i])
		}
	}
	// Both control bits and all 14 ID bits set.
	q = PartialDict4{m: 1, degree: 1, events: []uint16{0xffff}}
	q.restore(got[:4], tmp)
	for i, v := range got[:4] {
		if v != -tmp[4*(partialLimit-1)+i] {
			t.Fatal("full event word")
		}
	}
	// The final representable row ID needs no out-of-range stop event.
	n := partialEvents([]uint16{65534, 65535}, 65536, func(i int, tag uint16) {
		if i != 65534 || tag != 0 {
			t.Fatal(i, tag)
		}
	})
	if n != 1 {
		t.Fatal(n)
	}
}
