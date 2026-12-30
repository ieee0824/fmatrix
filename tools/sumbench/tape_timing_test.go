package main

import (
	"fmatrix/internal/single"
	"testing"
)

func TestTapeRoster(t *testing.T) {
	d := sample{"binary", "public", []int8{0, 1, 1, 0, 1, 0, 1, 1, 0, 0, 0, 0}, 3, 4, true}
	for _, phase := range []string{"setup", "product"} {
		jobs := tapeVariants.jobs([]sample{d}, phase)
		if phase == "setup" && len(jobs) != 1 || phase == "product" && len(jobs) != 2 {
			t.Fatal(jobs)
		}
		for _, job := range jobs {
			want := map[string]bool{}
			for _, name := range tapeRecipes(d) {
				want[name] = true
			}
			if len(want) != 28 || !want[tapeVariants.anchor] || !want["stream-price"] || !want["tree"] || !want["bits"] {
				t.Fatal(want)
			}
			if job.N == 0 {
				delete(want, "dense")
			}
			if single.BLASSequence != nil {
				want["blas"] = true
			}
			for _, method := range job.Methods() {
				if !want[method.Name] || job.N == 0 && method.Cap < 1 {
					t.Fatal(job, method.Name)
				}
				delete(want, method.Name)
				method.Run()
			}
			if len(want) > 0 {
				t.Fatal(want)
			}
		}
	}
}

func TestTapeProducts(t *testing.T) {
	for _, a := range [][]int8{
		make([]int8, 12),
		{2, 3, -2, 1, 0, 0, 0, 0, 2, 3, 1, -1},
		{1, 0, 1, 1, 1, 0, 1, 1, 0, 1, 1, 1},
	} {
		d := sample{"small", "test", a, 3, 4, false}
		tree := mergePlan(d, "tree")
		for _, n := range []int{1, 4, 5} {
			q := queries(d, n)
			for _, name := range []string{"binary", "binary-scalar", "runs", "stages", "rings", "carry", "fold", "trim", "first", "grown", "grown-runs", "stream", "stream-price"} {
				p := tapePlan(d, name, n)
				q.method(name, p).Run()
				switch name {
				case "stream", "stream-price":
				case "grown", "grown-runs", "trim":
					if p.adds < tree.adds || p.muls != tree.muls {
						t.Fatal(n, name)
					}
				default:
					if p.adds != tree.adds || p.muls != tree.muls {
						t.Fatal(n, name)
					}
				}
			}
		}
	}
}
