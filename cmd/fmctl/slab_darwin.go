package main

import (
	fm "fmatrix"
	"fmt"
)

const slabStart = 150

var slabs = [...]struct {
	depth, width int
	layout       fm.SlabLayout
}{
	{64, 24, fm.SlabPanels}, {64, 32, fm.SlabPanels}, {64, 40, fm.SlabPanels},
	{80, 16, fm.SlabPanels}, {80, 24, fm.SlabPanels}, {80, 32, fm.SlabPanels},
	{96, 16, fm.SlabPanels}, {96, 24, fm.SlabPanels}, {96, 32, fm.SlabPanels},
	{128, 16, fm.SlabPanels}, {128, 24, fm.SlabPanels}, {160, 16, fm.SlabPanels},
	{48, 40, fm.SlabPanels}, {32, 64, fm.SlabPanels},
	{64, 32, fm.SlabWeights}, {80, 24, fm.SlabWeights}, {96, 24, fm.SlabWeights}, {96, 32, fm.SlabWeights},
	{64, 32, fm.SlabRows}, {80, 24, fm.SlabRows}, {96, 24, fm.SlabRows}, {96, 32, fm.SlabRows},
}

func init() {
	for j, s := range slabs {
		prefix := [...]string{"", "slab", "weight", "unpacked"}[s.layout]
		name := fmt.Sprintf("%s-d%d-w%d", prefix, s.depth, s.width)
		modes[name] = uint32(slabStart + j)
		benchNames = append(benchNames, name)
	}
}
func slabMode(id uint32) bool { return id >= slabStart && id < slabStart+uint32(len(slabs)) }
