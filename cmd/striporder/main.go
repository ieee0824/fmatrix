// Command striporder compares independent DP implementations of byte
// window assignment. Each line of stdin is an array of demands in JSON.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"fmatrix/internal/striporder"
)

func run(r io.Reader, w io.Writer) error {
	dec, enc := json.NewDecoder(r), json.NewEncoder(w)
	for {
		var q []int
		if err := dec.Decode(&q); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		a, b, c, ok := striporder.Solve(q)
		if !ok {
			return fmt.Errorf("invalid demands %v", q)
		}
		x, y, z, ok := striporder.SolveRing(q)
		if !ok || x != a || y != b || z != c {
			return fmt.Errorf("inconsistent plans %v", q)
		}
		for _, p := range []striporder.Plan{a, b, c} {
			if end, ok := p.Size(q); !ok || end != p.Words {
				return fmt.Errorf("invalid order %v", p)
			}
		}
		if err := enc.Encode([3]striporder.Plan{a, b, c}); err != nil {
			return err
		}
	}
}

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
