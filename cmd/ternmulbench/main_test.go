//go:build darwin || linux

package main

import (
	"testing"

	"fmatrix/internal/single"
)

func TestSchedules(t *testing.T) {
	for set, count := range map[string]int{"check": 648, "pilot": 66, "confirm": 103, "lanes": 96, "tails": 300, "streaming": 12, "duets": 44, "spans": 75, "edge3": 90, "carry": 75, "carrylong": 75, "wing": 87, "wingtail": 48, "strips": 100, "stripedge": 72, "sum2": 73, "radix": 160, "radwide": 135, "nine": 150, "nine4": 75, "cover": 184, "cover4": 92, "edgerule": 288, "edgerule4": 144, "fringe": 238, "fringe4": 119, "together": 284, "together4": 142, "linear": 124, "rescue": 162, "routing": 264, "classify": 132, "patch": 216} {
		seen := map[string]bool{}
		for _, q := range cases(set) {
			if seen[q.id()] || q.m < 1 || q.k < 1 || q.n < 1 || q.k > 131071 {
				t.Fatal(set, q)
			}
			if q.m > 4096 && (set == "nine" || set == "radix" || set == "strips" || set == "stripedge") && q.k == 128 {
				t.Fatal("balanced panel too tall", q)
			}
			seen[q.id()] = true
		}
		if len(seen) != count {
			t.Fatal(set, len(seen))
		}
	}
}
func TestControls(t *testing.T) {
	defer single.Start()()
	for _, q := range []shape{{"short", 7, 128, 1}, {"short", 9, 129, 2}, {"edge", 8, 96, 3}, {"tail", 17, 255, 4}, {"strided", 31, 256, 5}, {"lanes", 17, 128, 1}, {"lanes", 15, 128, 2}, {"lanes", 509, 128, 3}, {"lanes", 257, 128, 4},
		{"duets", 7, 128, 1}, {"duets", 8, 128, 2}, {"duets", 31, 128, 2},
		{"spans", 509, 1024, 4}, {"spans", 16, 128, 4}, {"spans", 128, 416, 4},
		{"edge3", 8, 7, 3}, {"edge3", 509, 96, 3},
		{"carry", 9, 128, 1}, {"carry", 10, 128, 2}, {"carry", 11, 128, 4},
		{"carrylong", 80, 384, 1}, {"carrylong", 509, 256, 2}, {"carrylong", 30, 1024, 4},
		{"wing", 80, 384, 4}, {"wing", 20, 1024, 6}, {"wing", 40, 128, 8},
		{"wingtail", 18, 128, 4}, {"wingtail", 79, 1024, 6}, {"wingtail", 509, 128, 8},
		{"strips", 10, 128, 1}, {"strips", 480, 256, 2}, {"stripedge", 39, 128, 2}, {"stripedge", 78, 1024, 1}, {"sum2", 23, 256, 2}, {"sum2", 80, 257, 2},
		{"together", 17, 128, 1}, {"together", 11, 2048, 2}, {"together", 48, 8192, 2},
		{"together4", 1, 128, 4}, {"together4", 3, 512, 4}, {"together4", 45, 2048, 4}, {"together4", 53, 8192, 4},
		{"fringe", 1, 128, 1}, {"fringe", 2, 2048, 2}, {"fringe", 39, 256, 1}, {"fringe", 53, 8192, 2},
		{"fringe4", 3, 128, 4}, {"fringe4", 4, 2048, 4}, {"fringe4", 36, 2048, 4}, {"fringe4", 51, 256, 4},
		{"edgerule", 44, 384, 1}, {"edgerule", 52, 384, 2}, {"edgerule", 67, 2048, 2},
		{"edgerule4", 62, 2048, 4}, {"edgerule4", 98, 896, 4},
		{"cover", 21, 1024, 1}, {"cover", 35, 1024, 2}, {"cover", 79, 128, 1}, {"cover", 87, 128, 2}, {"cover4", 63, 1024, 4}, {"cover4", 88, 128, 4},
		{"nine", 18, 128, 1}, {"nine", 37, 1024, 2}, {"nine", 719, 128, 2}, {"nine4", 19, 128, 4}, {"nine4", 144, 1664, 4},
		{"radix", 238, 128, 1}, {"radix", 239, 1024, 2}, {"radix", 240, 384, 1},
		{"radwide", 19, 128, 4}, {"radwide", 39, 128, 6}, {"radwide", 78, 1024, 8},
	} {
		x := makeInput(q, 172)
		impl := map[string]*engine{}
		for _, name := range methods(q, single.BLASSequence != nil) {
			e := scheduledEngine(x, name, impl)
			if base := map[string]string{"nine36": "nine18", "same9": "nine18", "same48": "b48", "b48": "b16", "s30": "s10", "f40": "f10"}[name]; base != "" {
				if &e.c[0] != &impl[base].c[0] || e.stream == nil || impl[base].stream == nil {
					t.Fatal("unshared stream", q, name)
				}
			}
			impl[name] = e
			if e.views != nil {
				key := "look"
				if q.n <= 2 {
					key = "look30"
				}
				if a := impl[key]; a == nil || a.views != e.views || &a.c[0] != &e.c[0] || a.left != e.left || a.scratch != e.scratch {
					t.Fatal("unshared radix views", q, name)
				}
			}
			if q.band == "sum2" && (name == "added" || name == "direct" || name == "again") {
				want := int64(0)
				if q.k > 128 && (name == "direct" || q.k%128 != 0) {
					want = int64(8 * min(q.m, 4096))
				}
				if e.scratch != want {
					t.Fatal(q, name, "workspace", e.scratch, want)
				}
			}
			if name == "route" && (&e.c[0] == &impl["cover"].c[0] || &e.c[0] == &impl["nine18"].c[0]) {
				t.Fatal("route must be independently prepared")
			}
			scan := name == "apart" || name == "pairs" || name == "together"
			if name == "copyfringe" || name == "fringe128" || scan || name == "copytogether" {
				ref := impl["fringe"]
				if &e.c[0] != &ref.c[0] || e.left != ref.left || e.scratch != ref.scratch {
					t.Fatal("fringe control")
				}
				old := e.run
				calls := 0
				e.run = func(i int) { calls++; old(i) }
				e.batch(1)
				if (name == "fringe128" || scan) && calls != rights {
					t.Fatal("batch still bound to unblocked plan")
				}
				e.run = old
			}
			if name == "copycover" && &e.c[0] != &impl["cover"].c[0] {
				t.Fatal("cover output")
			}
			if name == "again" && &e.c[0] != &impl["added"].c[0] {
				t.Fatal("add control")
			}
			if name == "twin" && &e.c[0] != &impl["short"].c[0] {
				t.Fatal("twin output")
			}
			e.verify(x)
			e.pack()
			e.verify(x)
			if e.left < 1 || e.scratch < 0 {
				t.Fatal(q, name)
			}
			if name != "blas" {
				if n := testing.AllocsPerRun(6, func() { e.batch(1) }); n != 0 {
					t.Fatal(q, name, n)
				}
			}
		}
	}
}
