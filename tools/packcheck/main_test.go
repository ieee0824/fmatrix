package main

import (
	"bytes"
	"encoding/csv"
	"math/big"
	"os"
	"testing"
)

// Recover the storage price as a positive weighted interval coverage
// function. This checks the scratch sum without iterating over gaps.
func covered(e example, selected []int) *big.Int {
	total := new(big.Int)
	var weight big.Int
	for _, d := range selected {
		top := e.k - 1
		if d == e.h {
			top++
		}
		total.Add(total, weight.Binomial(int64(top), int64(d)))
	}
	for b := 1; b < e.h; b++ {
		for a := 1; a <= b; a++ {
			for _, d := range selected {
				if a <= d && d <= b {
					total.Add(total, weight.Binomial(int64(e.k-b+a-2), int64(a-1)))
					break
				}
			}
		}
	}
	return total
}

func TestReference(t *testing.T) {
	var buffer bytes.Buffer
	if err := csv.NewWriter(&buffer).WriteAll(report()); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile("../../results/packcheck/counts.csv")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(saved, buffer.Bytes()) {
		t.Fatal("recomputed reference differs from counts.csv")
	}
	var masks, partitions int
	for _, e := range examples {
		g, _ := groups(e, number(e.cap))
		for _, p := range g {
			got := covered(e, p.degrees)
			if got.Cmp(&p.words) != 0 {
				t.Fatal(e.name, p.degrees, got, &p.words)
			}
		}
		masks += len(g)
		enumerate(len(e.deg), func(_ []int, _ int) { partitions++ })
	}
	if masks != 464 || partitions != 1337 {
		t.Fatal(masks, partitions)
	}
	t.Log("subsets", masks, "partitions", partitions)
}
