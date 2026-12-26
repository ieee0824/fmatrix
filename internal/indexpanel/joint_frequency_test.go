//go:build !armprobe

package indexpanel

import "testing"

func TestJointFrequency(t *testing.T) {
	// Include a zero key, all 256 codes (0 and 255 included), more
	// sampled keys than codes and many collisions in the bounded map.
	key := func(i int) jointKey {
		return jointKey{byte(i), byte(i >> 8), byte(i >> 6), byte(i >> 3), byte(i * 3)}
	}
	for _, n := range []int{1, 2, 15, 16, 255, 256, 4095, 4096} {
		f := newJointFrequency(n)
		if !f.empty() || f.count(key(0)) != 0 {
			t.Fatal("fresh frequency")
		}
		for i := range n {
			for range 1 + i%5 {
				f.add(key(i))
			}
		}
		seen := map[jointKey]bool{}
		for _, k := range f.keys() {
			if seen[k] {
				t.Fatal("duplicate key")
			}
			seen[k] = true
		}
		if f.empty() || len(seen) != n || f.count(key(n)) != 0 {
			t.Fatal("number of occupied keys", n)
		}
		var list []jointKey
		for i := range n {
			k := key(i)
			if !seen[k] || f.count(k) != 1+i%5 {
				t.Fatal("wrong frequency", n, i)
			}
			if i < 256 {
				list = append(list, k)
			}
		}
		idx := newJointLookup(list)
		for i, k := range list {
			if v, ok := idx.lookup(k); !ok || int(v) != i {
				t.Fatal("wrong lookup", n, i)
			}
		}
		if _, ok := idx.lookup(key(len(list))); ok || idx.size() != len(list) {
			t.Fatal("lookup size or membership", n)
		}
	}
}
