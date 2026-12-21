package fixture

import (
	"slices"
	"testing"
)

func TestImageProduct(t *testing.T) {
	d := []byte{0, 0, 8, 3, 0, 0, 0, 2, 0, 0, 0, 2, 0, 0, 0, 2, 0, 1, 2, 255, 4, 5, 6, 7}
	a, b, err := imageRange(d, 1, 4, 2, 2, 2, 2, 0, 0)
	if err != nil || !slices.Equal(a, []float32{0, 1, 2, 255}) || !slices.Equal(b, []float32{0, 4, 1, 5, 2, 6, 255, 7}) {
		t.Fatal(a, b, err)
	}
	for _, bad := range [][]byte{d[:23], append(d, 0), d[1:]} {
		if _, _, err := imageRange(bad, 1, 4, 2, 2, 2, 2, 0, 0); err == nil {
			t.Fatal("bad size")
		}
	}
	_, b, err = imageRange(d, 1, 4, 1, 2, 2, 2, 0, 1)
	if err != nil || !slices.Equal(b, []float32{4, 5, 6, 7}) {
		t.Fatal("overlapping inputs", b, err)
	}
	if _, _, err := imageRange(d, 1, 4, 2, 2, 2, 2, 0, 1); err == nil {
		t.Fatal("overrun")
	}
	a, b, err = imageRange(d, 1, 4, 1, 2, 2, 2, 1, 0)
	if err != nil || !slices.Equal(a, []float32{4, 5, 6, 7}) || !slices.Equal(b, []float32{0, 1, 2, 255}) {
		t.Fatal("first offset", a, b, err)
	}
	if _, _, err = imageRange(d, 2, 4, 1, 2, 2, 2, 1, 0); err == nil {
		t.Fatal("first overrun")
	}
	if _, _, err = MNISTTail(9999, 784, 2); err == nil {
		t.Fatal("overlap")
	}
	d[2] = 9
	if _, _, err := imageRange(d, 1, 4, 2, 2, 2, 2, 0, 0); err == nil {
		t.Fatal("bad IDX type")
	}
}
