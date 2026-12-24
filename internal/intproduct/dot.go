package intproduct

// DotRows multiplies a row-major m*k int32 matrix by n contiguous
// columns of length k. Inputs are already in the desired order.
func DotRows(out []int64, a, bt []int32, m, k, n int) {
	for i := range m {
		row := a[i*k : (i+1)*k]
		columns := bt
		for j := range n {
			out[i*n+j] = dot(row, columns[:k])
			columns = columns[k:]
		}
	}
}
