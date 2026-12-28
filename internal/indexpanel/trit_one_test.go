//go:build !armprobe

package indexpanel

import "testing"

func TestRawOneUsesUnchangedSignedLists(t *testing.T) {
	const m = 129
	var a [m * 128]int8
	var b [128 * 4]int8
	var r [128]int8
	var n int
	for i := range m {
		for j := range i {
			idx := 128*i + (127+37*j)%128
			a[idx] = int8(2*((j+i)%2) - 1)
			n++
		}
	}
	for i := range b {
		b[i] = int8(i*19 - 128)
	}
	p, err := PackTrit(a[:], m, 128, TritRaw, 2*m+n, nil)
	if err != nil || p.WorkLen1() != 0 {
		t.Fatal(err)
	}
	var four [4 * m]int32
	if err = p.Mul4(four[:], b[:], nil); err != nil {
		t.Fatal(err)
	}
	var got [m]int32
	if p.Mul1(got[:m-1], r[:], nil) != ErrShape || p.Mul1(got[:], r[:127], nil) != ErrShape {
		t.Fatal("guard")
	}
	for lane := range 4 {
		for j := range r {
			r[j] = b[4*j+lane]
		}
		if err = p.Mul1(got[:], r[:], nil); err != nil {
			t.Fatal(err)
		}
		for i, v := range got {
			var want int32
			for j, x := range a[128*i : 128*i+128] {
				want += int32(x) * int32(r[j])
			}
			if v != want || v != four[4*i+lane] {
				t.Fatal(i, lane, v, want)
			}
		}
	}
}
