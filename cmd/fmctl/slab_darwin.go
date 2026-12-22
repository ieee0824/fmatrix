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

func init() {
	for i := range 16 {
		id := uint32(180 + i)
		h := [8]string{"32", "64", "96", "128", "192", "256", "384", "copy128"}[i%8]
		name := fmt.Sprintf("block-d%d-h%s", blockDepth(id), h)
		modes[name] = id
		benchNames = append(benchNames, name)
	}
}

func blockMode(id uint32) bool { return id >= 180 && id <= 195 }
func blockDepth(id uint32) int {
	if id >= 188 {
		return 80
	}
	return 96
}

const sumStart = 200

var sumModes = [...]struct {
	name   string
	depth  int
	layout fm.SlabLayout
}{
	{"sum80", 80, fm.SlabPanels}, {"sum64", 64, fm.SlabPanels}, {"sum96", 96, fm.SlabPanels}, {"sum128", 128, fm.SlabPanels},
	{"sum80-weight", 80, fm.SlabWeights}, {"sum96-weight", 96, fm.SlabWeights},
	{"sum80-raw", 80, fm.SlabRows}, {"sum96-raw", 96, fm.SlabRows},
}

func init() {
	for i, s := range sumModes {
		modes[s.name] = sumStart + uint32(i)
		benchNames = append(benchNames, s.name)
	}
}
func sumMode(id uint32) bool { return id >= sumStart && id < sumStart+uint32(len(sumModes)) }
