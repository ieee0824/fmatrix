package intproduct

import "fmatrix/corner"

// Suffixes prepares all row suffixes when the same dense A will be
// multiplied with different right operands. The table costs 8*m*k bytes.
func Suffixes(a []int32, k int) []int64 {
	table := make([]int64, len(a))
	for base := 0; base < len(a); base += k {
		var sum int64
		for t := base + k - 1; t >= base; t-- {
			sum += int64(a[t])
			table[t] = sum
		}
	}
	return table
}

// FromSuffixes uses the precomputed table of A and the changes of B.
func FromSuffixes(dst, table []int64, f []corner.Entry, k, n int) {
	for len(dst) > 0 {
		row := dst[:n]
		clear(row)
		suffix := table[:k]
		for i := range f {
			e := &f[i]
			row[e.Col] += suffix[e.Row] * e.Value
		}
		for j := 1; j < n; j++ {
			row[j] += row[j-1]
		}
		table = table[k:]
		dst = dst[n:]
	}
}
