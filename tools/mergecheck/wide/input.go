package main

import "math/bits"

const block = 8
const defaultSeed uint32 = 71027

func indicator(ok bool) int64 {
	if ok {
		return 1
	}
	return 0
}

func parity(k int) int64 { return int64(bits.OnesCount(uint(k)) & 1) }

// The command permits n = 16,64,256 only. Build positive entries
// directly in int64, widening before the large products. Patch and
// kernel are the same controls as tools/mergecheck/twoside.
func matrices(root int, family string, seed uint32) ([]int64, []int64) {
	n := root * root
	N := int64(n)
	K := 64 * N
	if family == "wide" {
		K = 8 * block * block * N * N * N
	}
	a, b := make([]int64, n*n), make([]int64, n*n)
	for k := range n {
		freq := 1
		if k != 0 {
			freq = n / (k & -k)
		}
		for j := range n {
			i := k*n + j
			a[i] = 1 + indicator(k == j)
			b[i] = a[i]
			if family != "patch" {
				b[i] += K * (2*N + int64(freq)*(1-2*parity(k&j)))
			}
		}
	}
	if family == "wide" {
		fillWide(a, b, n, root, seed)
		return a, b
	}
	for u := range n / 8 {
		x, y, z, h := 8*u+1, 8*u+2, 8*u+3, 8*u+4
		for i := range n {
			var v int64
			if family == "kernel" {
				a[i*n+h] = int64(2*(i%root)+1) + indicator(i == h) + int64(4*root)*indicator(i == z)
				v = int64(4*(i+1)+1) + indicator(i == z)
			} else {
				f := i / root
				if u/root%2 != 0 {
					f = i % root
				}
				mask := parity((u % root) & f)
				a[i*n+x] += 2 * mask
				a[i*n+y] += 2 * mask
				a[i*n+h] = int64(2*(i+1)*(u+1)+1) + indicator(i == h)
				v = int64(2*(4+(u+1)*i)+1) + indicator(i == z)
				b[x*n+i] += 4*N*N + 8
				b[y*n+i] += 4*N*N + 8
			}
			a[i*n+z] = a[i*n+x] + a[i*n+y]
			b[x*n+i] -= v
			b[y*n+i] -= v
			b[z*n+i] = v
		}
	}
	return a, b
}

// Two nuisance rows per block disappear only after multiplication.
// Perturbations need not be random. This fully specified sequence just
// makes it possible to regenerate the examples without a data file.
func fillWide(a, b []int64, n, root int, seed uint32) {
	next := func() int64 {
		seed = 1664525*seed + 1013904223
		return int64(uint64(seed) * uint64(n) >> 32)
	}
	const p = block - 2
	for u := range n / (2 * block) {
		first := 2 * block * u
		z := first + p
		h := z + 2
		for i := range n {
			w := int64(n) * int64(i+1) * int64(i+1)
			v0 := 2*(w+next()) + 1 + indicator(i == z)
			v1 := 2*(w+next()) + 1 + indicator(i == z+1)
			var a0, a1 int64
			for l := range p {
				k := first + l
				a[i*n+k] += 2 * parity(k&i)
				a0 += a[i*n+k]
				a1 += int64(l+1) * a[i*n+k]
				b[k*n+i] -= v0 + int64(l+1)*v1
			}
			a[i*n+z], a[i*n+z+1] = a0, a1
			b[z*n+i], b[(z+1)*n+i] = v0, v1
			a[i*n+h] = int64(2*(i%root)+1) + indicator(i == h) + int64(4*root)*indicator(i == z+1)
		}
	}
}
