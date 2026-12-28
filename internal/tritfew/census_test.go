package tritfew

import (
	"reflect"
	"testing"
)

func TestCensus(t *testing.T) {
	if _, err := Census(nil, 0); err != ErrShape {
		t.Fatal(err)
	}
	for _, m := range []int{1, 6, 7, 8, 17, 32, 35, 78, 127, 128, 129, 257, 509, 4096} {
		a := make([]int8, 128*m)
		for _, q := range []int{0, 1, 13, 29, 50, 90, 112, 127, 128} {
			for i := range a {
				a[i] = 0
				if (i*31+i/128*7)%128 < q {
					a[i] = int8(1 - 2*(i&1))
				}
			}
			src := append([]int8(nil), a...)
			ref, err := Choose(a, m)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range []func([]int8, int) (Reader, error){Guard, Census} {
				p, err := f(a, m)
				if err != nil || !reflect.DeepEqual(p, ref) || !reflect.DeepEqual(src, a) {
					t.Fatal(m, q, err)
				}
			}
			if _, r, _ := countEstimate(a, m, false); r != m {
				t.Fatal("census", r, m)
			}
		}
		a[len(a)-1] = -128
		if _, err := Census(a, m); err != ErrTrit {
			t.Fatal(err)
		}
	}
}
