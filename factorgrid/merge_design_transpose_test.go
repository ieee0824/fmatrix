package factorgrid

import "testing"

func TestMergeTransposeDesign(t *testing.T) {
	count, tests := 0, 0
	for d := 2; d <= 140; d++ {
		best := make([]uint64, d+1)
		coverSchedules(d, func(widths []int) {
			count++
			k, e := MergeScheduleTransposeRatio(d, widths)
			if e != nil || k < 1 || k > d {
				t.Fatal(d, widths, k, e)
			}
			fee := uint64(0)
			for m := d; m > 1; {
				b := widths[0]
				widths = widths[1:]
				for i := 0; i < m; i += b {
					for u := uint64(2); u <= uint64(min(b, m-i)); u++ {
						fee += u * (u - 1) / 2
					}
				}
				m = 1 + (m-1)/b
			}
			if best[k] == 0 || fee < best[k] {
				best[k] = fee
			}
		})
		for _, x := range best {
			if x == 0 {
				continue
			}
			for _, s := range []uint64{x, x - 1} {
				if s < uint64(d-1) {
					continue
				}
				tests++
				k := 1
				for best[k] == 0 || best[k] > s {
					k++
				}
				z, e := DesignMergeTranspose(d, s)
				if e != nil || z.Cover != k || z.Splits != best[k] || z.States == 0 || z.Trials == 0 {
					t.Fatal(d, s, k, best, z, e)
				}
				v, e := MergeScheduleTransposeRatio(d, z.Degrees)
				if e != nil || v != z.Cover {
					t.Fatal("trace", d, s, z, e)
				}
				w, e := scheduleLevels(d, z.Degrees, s)
				if e != nil || w.splits != z.Splits {
					t.Fatal("splits", d, s, z, e)
				}
			}
		}
	}
	if count != 83661 || tests != 2369 {
		t.Fatal(count, tests)
	}
}

func TestMergeTransposeDesignScaling(t *testing.T) {
	for _, u := range []struct {
		d, k int
		cost uint64
	}{
		{128, 6, 315}, {1024, 7, 3072}, {4096, 9, 9611}, {65536, 11, 138973}, {1000000, 11, 2930778},
	} {
		z, e := DesignMergeTranspose(u.d, uint64(3*u.d))
		if e != nil || z.Splits != u.cost || z.Cover != u.k {
			t.Fatal(u, z, e)
		}
		v, e := MergeScheduleTransposeRatio(u.d, z.Degrees)
		if e != nil || v != z.Cover {
			t.Fatal("large trace", z, e)
		}
	}
	for _, d := range []int{0, 1} {
		z, e := DesignMergeTranspose(d, 0)
		if e != nil || z.Cover != 1 || z.Splits != 0 || z.Active != d || len(z.Degrees) != 0 {
			t.Fatal(z, e)
		}
	}
	for _, d := range []int{-1, linearMax + 1} {
		if _, e := DesignMergeTranspose(d, 0); e != ErrShape {
			t.Fatal(d, e)
		}
	}
	if _, e := DesignMergeTranspose(5, 3); e != ErrMergeLimit {
		t.Fatal(e)
	}
}
