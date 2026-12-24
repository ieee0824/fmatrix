// Package wire describes trusted, little-endian in-RAM test records.
// The first four uint32 words are magic, total bytes, count, mode.
// Mode bit 0 reverses methods. Modes 2/3 count, 4/5 sample rank, and
// 6/7 run a fixed-left series (7 also reverses right operands).
// 8 checks counter exclusion. 9 is unused. 10/11 verify output
// segments in place. 12/13 measure bounded windows and estimators.
// Each record has eight words: bytes, m, k, n, zA, zB, methods, flags.
// Either A and B int32 values or E and F corner.Entry arrays follow.
// Optional gap vectors have m+n int32 values. Unless NoOutput is set,
// answers are m*n int64. NoOutput is valid in rank/window diagnostics.
// Fixed-left and segmented modes have their own record contents.
package wire

const (
	Magic      = 0x31545041 // APT1
	DenseInput = 1
	TimeGaps   = 2
	NoOutput   = 4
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
	Stream
	Table // fixed-left series only
	Panel24
	Panel48
	Panel96
	Panel192
	Visit48
	Methods
)

const (
	ReadA = 0xff01
	ReadB = 0xff02
)

var Names = [Methods]string{
	"degree", "span", "switch", "point", "position", "dense", "one-right", "one-left",
	"gaps", "rows", "stars", "overlap", "word", "gap-rows", "unit", "word-add",
	"word-run", "scaled", "scaled-go", "unpacked", "word-lift", "scaled-runs", "stream", "table",
	"panel24", "panel48", "panel96", "panel192", "visit48",
}
