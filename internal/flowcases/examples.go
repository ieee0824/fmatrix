// Package flowcases provides deterministic signed matrix fixtures and
// independent integer controls for the propagation experiments.
package flowcases

// Case holds an M-by-K matrix A and four K-by-N right matrices.
// All matrices are row-major. Prefix chooses a left-fold expression tree.
type Case struct {
	Name, Group string
	M, K, N     int
	A           []int64
	B           [4][]int64
	Prefix      bool
}

func example(name, group string, m, k int) Case {
	c := Case{Name: name, Group: group, M: m, K: k, N: 1, A: make([]int64, m*k)}
	for z := range c.B {
		c.B[z] = make([]int64, k)
	}
	return c
}

// Examples returns ten independent single-column fixtures. The first
// seven keep the active expressions fixed while scaling the input by
// 1, 2, 3, 4. The last three change the cancelling values themselves.
func Examples() []Case {
	return []Case{
		fork("fork-plus", 1), fork("fork-minus", -1),
		ready("ready-empty", 0), ready("ready-arrived", 2),
		opposite(),
		reuse("reuse-shared", 0), reuse("reuse-distinct", 1),
		denseGroups("groups-all", 32, false),
		denseGroups("groups-eight", 8, false),
		denseGroups("groups-scaled", 8, true),
	}
}

// A. A shared subtraction with a missing first operand forks twice.
func fork(name string, sign int64) Case {
	c := example(name, "fork", 256, 512)
	for i := range c.M {
		base := i*c.K + 4*(i/2)
		c.A[base], c.A[base+1], c.A[base+2+i%2] = 1, -1, sign
	}
	for z, b := range c.B {
		t := int64(z + 1)
		for j := 0; j < c.K; j += 4 {
			b[j+1], b[j+2], b[j+3] = 7*t, 2*t, 3*t
		}
	}
	return c
}

// B. Only the arrival of the first input changes between these cases.
func ready(name string, first int64) Case {
	c := example(name, "ready", 512, 512)
	for i := range c.M {
		base := i*c.K + 8*(i/8)
		j := int64(i%8 + 1)
		c.A[base], c.A[base+2], c.A[base+3], c.A[base+4] = j, 1, -1, -j
	}
	for z, b := range c.B {
		t := int64(z + 1)
		for j := 0; j < c.K; j += 8 {
			b[j], b[j+3], b[j+4] = first*t, t, t
		}
	}
	return c
}

// C. All surviving output terms request the same opposite value.
func opposite() Case {
	c := example("opposite", "opposite", 511, 512)
	for i := range c.M {
		c.A[i*c.K+i], c.A[i*c.K+c.K-1] = 1, -1
	}
	for z, b := range c.B {
		b[c.K-1] = int64(z + 1)
	}
	return c
}

// D. Shared names after elimination versus equal values at distinct IDs.
func reuse(name string, middle int64) Case {
	c := example(name, "reuse", 510, 512)
	c.Prefix = true
	for i := range c.M {
		r := c.A[i*c.K:][:c.K]
		r[0], r[i+1], r[c.K-1] = 1, 1, 1
	}
	for z, b := range c.B {
		t := int64(z + 1)
		for j := range b {
			b[j] = middle * t
		}
		b[0], b[c.K-1] = 2*t, 3*t
	}
	return c
}

// E. Every six adjacent base-four digits identify the row. The recurrence
// can be inverted by subtracting a function of the other five digits.
// Half-group products never vanish. A four-column group cancels exactly
// when its last input lacks the extra unit, even in the scaled variant.
func denseGroups(name string, active int, scaled bool) Case {
	const groups = 32
	c := example(name, "groups", 4096, 4*groups)
	table := [4][4]int64{{1, 1, -3, 1}, {1, -4, 1, 2}, {-5, 1, 1, 3}, {2, 1, -7, 4}}
	if scaled {
		for i := range table {
			for j := range table[i] {
				table[i][j] *= 12 / int64(j+1)
			}
		}
	}
	for i := range c.M {
		var u [groups]int
		for j := range 6 {
			u[j] = (i >> (2 * j)) & 3
		}
		for g := 0; g+6 < groups; g++ {
			u[g+6] = (u[g] + (u[g+1]+1)*(u[g+2]+1) + u[g+3]*u[g+4] + u[g+5] + g*g/4 + g) & 3
		}
		for g, digit := range u {
			copy(c.A[i*c.K+4*g:][:4], table[digit][:])
		}
	}
	for z, b := range c.B {
		for g := range groups {
			t := int64(5 + (g+z)%7)
			for j := range 4 {
				b[4*g+j] = t
				if scaled {
					b[4*g+j] *= int64(j + 1)
				}
			}
			if g < active {
				b[4*g+3]++
			}
		}
	}
	return c
}
