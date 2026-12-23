// Package wire describes trusted, little-endian in-RAM test records.
// The first four uint32 words are magic, total bytes, count, mode.
// Mode bit 0 reverses the methods and bit 1 selects counting passes.
// Each record has eight words: bytes, m, k, n, zA, zB, methods, flags.
// Either A and B int32 values or E and F corner.Entry arrays follow.
// Optional gap vectors have m+n int32 values. Answers are m*n int64.
package wire

const (
	Magic      = 0x31545041 // APT1
	DenseInput = 1
	TimeGaps   = 2
	MaxInput   = 96 << 20
	MaxOutput  = 32 << 20
	MaxWork    = 32 << 20
)

const (
	Degree = iota
	Span
	Switch
	Point
	Position
	Dense
	Right
	Left
	Gap
	Rows
	Stars
	Overlap
	Word
	GapRows
	Unit
	WordAdd
	WordRun
	Scaled
	ScaledGo
	Unpacked
	WordLift
	ScaledRuns
	Methods
)

const (
	ReadA = 0xff01
	ReadB = 0xff02
)

var Names = [Methods]string{"degree", "span", "switch", "point", "position", "dense", "one-right", "one-left", "gaps", "rows", "stars", "overlap", "word", "gap-rows", "unit", "word-add", "word-run", "scaled", "scaled-go", "unpacked", "word-lift", "scaled-runs"}
