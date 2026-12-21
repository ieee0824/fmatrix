package main

import fm "fmatrix"

const batchStart = 120

var batchNames = [...]string{
	"full4-w4", "full4-w8", "full4-w16", "full4-w24", "full4-w32",
	"full4-p4", "full4-p8", "full4-p16", "full4-p24", "full4-p32",
	"rows8-w8", "rows8-w16", "rows8-w32", "rows8-p8", "rows8-p16", "rows8-p32",
	"rows4-w8", "rows4-w24", "rows4-p8", "rows4-p24",
	"long4-w8", "long4-w24", "long4-p8", "long4-p24",
	"full4-x8", "full4-x24", "full4-b8", "full4-b24",
}

func init() {
	for j, name := range batchNames {
		modes[name] = uint32(batchStart + j)
		benchNames = append(benchNames, name)
	}
}
func batchMode(id uint32) bool {
	return id >= batchStart && id < batchStart+uint32(len(batchNames))
}
func batchLayout(id uint32) fm.BatchLayout {
	switch {
	case id >= 130 && id <= 135:
		return fm.BatchRows8
	case id >= 136 && id <= 139:
		return fm.BatchRows4
	}
	return fm.BatchPanels4
}
