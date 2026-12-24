//go:build !arm || !arm.6 || purego

package blockdot

import "fmatrix/colpair"

func csrPanel(items []uint32, b []int8) lanes                  { return scalarCSRPanel(items, b) }
func pairPanel(items, buf []uint32) lanes                      { return scalarPairPanel(items, buf) }
func directPanel(items []uint32, b []int8) lanes               { return scalarDirectPanel(items, b) }
func densePanel(row []int8, buf []uint32) lanes                { return scalarDensePanel(row, buf) }
func denseTable(b []int8, buf []uint32)                        { scalarDenseTable(b, buf) }
func formPanel(a, b []int8, buf []uint32)                      { scalarPairs(a, b, buf) }
func gatherPanel(b []int8, pairs []colpair.Pair, buf []uint32) { scalarGatherPanel(b, pairs, buf) }

func offsetPanel(items, buf []uint32, single bool) lanes {
	return scalarOffsetPanel(items, buf, single)
}
func csrTable4(b []int8, buf []uint32) { scalarCSRTable4(b, buf) }

func patchPanel(row []int8, items, buf []uint32, first int) lanes {
	return scalarPatchPanel(row, items, buf, first)
}

func (a *Slice4) stream(dst []int32, buf, extras []uint32) bool { return false }

func streamDense([]int32, []uint32, []int8, int) bool                { return false }
func streamRaw([]int32, []int8, []uint32, []uint32, bool) bool       { return false }
func streamPairs([]int32, []uint32, []uint32, []uint32) bool         { return false }
func streamOffsets([]int32, []uint32, []uint32, []uint32, bool) bool { return false }
