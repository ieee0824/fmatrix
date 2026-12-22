package residual

import (
	"math"
	"testing"
)

func TestRLE(t *testing.T) {
	// A single nonzero at t=0 for row 0 and at t=1 for row 1.
	l, ok := TryLeft([]float32{1, 0, 1, 2}, 2, 2, 4)
	if !ok {
		t.Fatal("missing left")
	}
	p, err := EncodeRuns([]float32{3, 3, 0, 0, 2, 0, 4, 4, 4, 4}, 2, 5)
	if err != nil {
		t.Fatal(err)
	}
	products, covered := p.Counts(l)
	if products != 3 || covered != 7 || p.Bytes() != 52 {
		t.Fatal(products, covered, p.Bytes())
	}
	if _, err := EncodeRuns(nil, 1, 1); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := EncodeRuns([]float32{float32(math.Inf(1))}, 1, 1); err != ErrValue {
		t.Fatal(err)
	}
	for _, f := range []func(){func() { p.Mul(nil, l) }, func() { p.Counts(Left{}) }} {
		func() {
			defer func() {
				if recover() != ErrShape {
					t.Error("missing panic")
				}
			}()
			f()
		}()
	}
}
