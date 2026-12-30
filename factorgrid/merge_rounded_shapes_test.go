package factorgrid

import (
	"strconv"
	"testing"
)

type roundedShape struct {
	name                 string
	r, lb, exact, actual int
	coefficient          func(i, j int) int
}

func roundedShapes() []roundedShape {
	return []roundedShape{
		{"dense", 20, 1814, 1861, 1866, func(i, j int) int {
			return 1 + (31*i+7*(j+1)+(i*j>>3))%5
		}},
		{"rare", 24, 117, 117, 117, func(i, j int) int {
			if (23*i+7*j+i/7)%11 == 0 {
				return 1
			}
			return 0
		}},
		{"slope", 128, 127, 127, 127, func(i, j int) int {
			if i >= j {
				return 1
			}
			return 0
		}},
		{"masks", 64, 1528, 1577, 1584, func(i, j int) int {
			c := i >> (j % 5) & 1
			if (i+j)%9 == 2 {
				c++
			}
			return c
		}},
	}
}

func (z roundedShape) entries(d int) []mergeEntry {
	var a []mergeEntry
	for j := range z.r {
		for i := range d {
			if c := z.coefficient(i, j); c != 0 {
				a = append(a, mergeEntry{i, j, int64(c)})
			}
		}
	}
	return a
}

func TestRoundedShapes(t *testing.T) {
	for _, z := range roundedShapes() {
		e := z.entries(128)
		_, exact := mergeIntervals(128, z.r, e)
		_, lb, actual := roundedIntervals(128, z.r, e, 4, 32)
		if lb != z.lb || exact != z.exact || actual != z.actual {
			t.Fatalf("%s lower/exact/actual %d/%d/%d want %d/%d/%d", z.name, lb, exact, actual, z.lb, z.exact, z.actual)
		}
	}
}

// Plan only. Include allocation, event construction and cut selection.
// Do not include input generation, compilation or matrix application.
func BenchmarkRoundedIntervals(b *testing.B) {
	for _, d := range []int{128, 512} {
		for _, z := range roundedShapes() {
			e := z.entries(d)
			prefix := z.name + "/" + strconv.Itoa(d)
			b.Run(prefix+"/exact", func(b *testing.B) {
				b.ReportAllocs()
				var cost int
				for b.Loop() {
					_, cost = mergeIntervals(d, z.r, e)
				}
				b.ReportMetric(float64(cost), "adds/tree")
			})
			b.Run(prefix+"/rounded", func(b *testing.B) {
				b.ReportAllocs()
				var lb, cost int
				for b.Loop() {
					_, lb, cost = roundedIntervals(d, z.r, e, 4, 32)
				}
				b.ReportMetric(float64(cost), "adds/tree")
				b.ReportMetric(float64(lb), "lower/tree")
			})
		}
	}
}
