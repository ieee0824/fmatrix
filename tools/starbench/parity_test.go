package main

import "testing"

func TestParityPlans(t *testing.T) {
	for _, s := range parityCases() {
		if s.k > 8 {
			continue
		}
		t.Run(s.name(), func(t *testing.T) {
			p := parityStudy(s)
			for _, n := range []int{1, 4} {
				q := p.query(n)
				for _, r := range p.product {
					q.method(r.name, r.compile(p.f))
				}
			}
		})
	}
}
