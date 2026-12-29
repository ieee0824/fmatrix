//go:build darwin || linux

package main

import (
	"slices"
	"testing"

	"fmatrix/internal/single"
)

func TestRoutingEngines(t *testing.T) {
	defer single.Start()()
	for _, m := range []int{80, 90, 100, 110, 240} {
		for _, n := range []int{1, 2} {
			var src *input
			for _, band := range routingBands {
				s := shape{band, m, 128, n}
				x := makeInput(s, routingSeed)
				groups := m / 10
				a := linearAssessment(x)
				switch band {
				case "rspread":
					src = x
					if a.eligible != (groups+1)/2 || a.runs != groups {
						t.Fatal(s, a)
					}
				case "rcluster", "rshuffle":
					if a.eligible != (groups+1)/2 || band == "rcluster" && a.runs != 2 || !slices.Equal(x.b, src.b) {
						t.Fatal(s, a)
					}
					seen := make([]bool, groups)
					for j := range groups {
						found := false
						for h := range groups {
							if seen[h] || !slices.Equal(x.a[j*1280:][:1280], src.a[h*1280:][:1280]) {
								continue
							}
							seen[h], found = true, true
							for r := range rights {
								if !slices.Equal(x.want[r][j*10*n:][:10*n], src.want[r][h*10*n:][:10*n]) {
									t.Fatal("answers", s, j, h)
								}
							}
							break
						}
						if !found {
							t.Fatal("group", s, j)
						}
					}
				case "ronly":
					if a.eligible != groups {
						t.Fatal(s, a)
					}
				case "rhard":
					if a.eligible != (groups+1)/2 {
						t.Fatal(s, a)
					}
				case "rquarter":
					if a.eligible != (groups+3)/4 {
						t.Fatal(s, a)
					}
				case "rnearly":
					if a.eligible != groups-1 {
						t.Fatal(s, a)
					}
				}
				eng := map[string]*engine{}
				for _, name := range methods(s, false) {
					e := scheduledEngine(x, name, eng)
					if eng[name] != nil {
						t.Fatal(s, name)
					}
					eng[name] = e
					e.verify(x)
				}
				if len(eng) != 20 {
					t.Fatal(s, len(eng))
				}
				for _, name := range []string{"scan64", "indexedall", "indexed", "copyindex", "indexlookup"} {
					e := eng[name]
					if &e.c[0] != &eng["look40"].c[0] || e.scratch != 0 {
						t.Fatal(s, name)
					}
					e.pack()
					e.verify(x)
				}
			}
		}
	}
}
