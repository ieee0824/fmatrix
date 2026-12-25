//go:build chainbench && !purego

package main

// Each case uses the same inputs and destination layout. The last two
// numbers are the count of scalar operations per iteration and the number
// of vector accumulators for 128 SDOTs. V adds a second, distinct set of
// 128 SDOTs split equally over V8..V15.
var capacityTests = []test{
	{"dot1", dot1, 'B', 0, 1},
	{"dot2", dot2, 'B', 0, 2},
	{"dot4", dot4, 'B', 0, 4},
	{"dotOnly", dotOnly, 'B', 0, 8},
	{"dot16", dot16, 'B', 0, 16},
	{"macOnly", macOnly, 'M', 128, 0},
	{"addOnly", addOnly, 'A', 128, 0},
	{"vecThenDot", vecThenDot, 'V', 0, 8},
	{"vecMix", vecMix, 'V', 0, 8},
	{"vecRound", vecRound, 'V', 0, 8},
	{"macThenDot", macThenDot, 'M', 128, 8},
	{"macMix", macMix, 'M', 128, 8},
	{"macThenDot16", macThenDot16, 'M', 128, 16},
	{"dotThenMac16", dotThenMac16, 'M', 128, 16},
	{"macMix16", macMix16, 'M', 128, 16},
	{"macPlus8", macPlus8, 'M', 8, 16},
	{"macPlus16", macPlus16, 'M', 16, 16},
	{"macPlus32", macPlus32, 'M', 32, 16},
	{"macPlus64", macPlus64, 'M', 64, 16},
	{"macPlus128", macPlus128, 'M', 128, 16},
	{"addThenDot", addThenDot, 'A', 128, 8},
	{"addMix", addMix, 'A', 128, 8},
	{"addThenDot16", addThenDot16, 'A', 128, 16},
	{"dotThenAdd16", dotThenAdd16, 'A', 128, 16},
	{"addMix16", addMix16, 'A', 128, 16},
	{"addPlus8", addPlus8, 'A', 8, 16},
	{"addPlus16", addPlus16, 'A', 16, 16},
	{"addPlus32", addPlus32, 'A', 32, 16},
	{"addPlus64", addPlus64, 'A', 64, 16},
	{"addPlus128", addPlus128, 'A', 128, 16},
}

//go:noescape
func dot1(dst *sums, src *operands, n int)

//go:noescape
func dot2(dst *sums, src *operands, n int)

//go:noescape
func dot4(dst *sums, src *operands, n int)

//go:noescape
func dot16(dst *sums, src *operands, n int)

//go:noescape
func vecRound(dst *sums, src *operands, n int)

//go:noescape
func macThenDot16(dst *sums, src *operands, n int)

//go:noescape
func dotThenMac16(dst *sums, src *operands, n int)

//go:noescape
func macMix16(dst *sums, src *operands, n int)

//go:noescape
func macPlus8(dst *sums, src *operands, n int)

//go:noescape
func macPlus16(dst *sums, src *operands, n int)

//go:noescape
func macPlus32(dst *sums, src *operands, n int)

//go:noescape
func macPlus64(dst *sums, src *operands, n int)

//go:noescape
func macPlus128(dst *sums, src *operands, n int)

//go:noescape
func addThenDot16(dst *sums, src *operands, n int)

//go:noescape
func dotThenAdd16(dst *sums, src *operands, n int)

//go:noescape
func addMix16(dst *sums, src *operands, n int)

//go:noescape
func addPlus8(dst *sums, src *operands, n int)

//go:noescape
func addPlus16(dst *sums, src *operands, n int)

//go:noescape
func addPlus32(dst *sums, src *operands, n int)

//go:noescape
func addPlus64(dst *sums, src *operands, n int)

//go:noescape
func addPlus128(dst *sums, src *operands, n int)
