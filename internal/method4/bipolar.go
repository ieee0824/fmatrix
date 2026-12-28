//go:build arm.6 && armprobe && bipolarprobe && signsprobe && narrowprobe && bytebookprobe && escapeprobe && fiveprobe && grayprobe && maskprobe && walkprobe && digit3probe && bookprobe && tritprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var BipolarNames = [...]string{"dense", "raw", "ref2", "ref4", "tile2", "tile4", "byte2", "byte4", "walk2", "walk4", "mask2", "mask4", "five2", "five4", "signs42", "signs44", "signs672", "signs674"}

func PrepareBipolar(id int, a []int8, m, k int, h []byte) (Plan, error) {
	if id < 0 || id >= len(BipolarNames) || k != 128 || m < 1 || m > 4096 || len(a) != 128*m || len(h) < 320 || len(h) > 1<<20 {
		return nil, indexpanel.ErrShape
	}
	if id >= 14 {
		return indexpanel.PackTritSigns(a, m, k, id-14)
	}
	if id == 10 || id == 11 {
		return PrepareGray(id-1, a, m, k, h)
	}
	keys := [...]int{0, 2, 3, 4, 7, 8, 19, 20, 11, 12, -1, -1, 25, 26}
	return PrepareNarrow(keys[id], a, m, k, h)
}
