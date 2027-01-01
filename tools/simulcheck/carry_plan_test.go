package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"testing"
)

// Recreate the left side alone. No SIMD, BLAS, reference outputs or
// recorded right operands are necessary to reproduce the packet plan.
func TestPortableCarryPlan(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_PLAN") != "1" {
		t.Skip("opt-in packet archive audit")
	}
	fmt.Println("plan,case,first,count,b,m,t,u,input_bound,provisional_bound")
	for _, c := range carryCases() {
		gen := rand.New(rand.NewPCG(c.seed, uint64(c.k)))
		r := &rowData{m: c.m, k: c.k, n: 1, a: make([]int8, c.m*c.k)}
		for i := range r.a {
			r.a[i] = int8(gen.IntN(3)) - 1
		}
		plan := r.carryRows()
		h := plan.h
		for group, pk := range plan.packets {
			total, observed := 0, 0
			for j := range r.k {
				v, scale := 0, 1
				for i := pk.first; i < pk.first+pk.count; i++ {
					x, y, z := int(r.a[i*c.k+j]), int(r.a[(i+h)*c.k+j]), int(r.a[(i+2*h)*c.k+j])
					if int(plan.left[i*c.k+j]) != x+pk.b*y+pk.b*pk.b*z {
						t.Fatal(c, i, j)
					}
					v += scale * (y - pk.u*x)
					scale *= pk.m
				}
				if int(plan.left[(h+group)*c.k+j]) != v || scale != pk.t {
					t.Fatal(c, pk, j, v)
				}
				total += oddAbs(v)
			}
			for i, scale := 0, 1; i < pk.count; i, scale = i+1, scale*pk.m {
				observed += (pk.b/2 + 4) * (pk.u + 1) * scale
			}
			if total > 1<<24 || observed > 1<<24 {
				t.Fatal(c, pk, total, observed)
			}
			fmt.Printf("plan,%s,%d,%d,%d,%d,%d,%d,%d,%d\n", c.name, pk.first, pk.count, pk.b, pk.m, pk.t, pk.u, total, observed)
		}
	}
}
