//go:build !purego

package lowbit

func (d *indexCursor) decode(out []int8) {
	if d.local {
		d.decodeLocal(out)
		return
	}
	if d.referenceRank(out) {
		return
	}
	blocks := len(out) / 128
	if blocks > 0 {
		var data *int8
		if d.literal != nil {
			data = &d.literal[0]
		}
		var n int
		switch d.bits {
		case 1:
			n = decodeIndex1(&out[0], &d.table[0], &d.code[0], data, blocks)
		case 2:
			n = decodeIndex2(&out[0], &d.table[0], &d.code[0], data, blocks)
		case 3:
			n = decodeIndex3(&out[0], &d.table[0], &d.code[0], data, blocks)
		case 4:
			n = decodeIndex4(&out[0], &d.table[0], &d.code[0], data, blocks)
		case 5:
			n = decodeIndex5(&out[0], &d.table[0], &d.code[0], data, blocks)
		case 6:
			n = decodeIndex6(&out[0], &d.table[0], &d.code[0], data, blocks)
		case 7:
			n = decodeIndex7(&out[0], &d.table[0], &d.code[0], data, blocks)
		}
		d.code = d.code[blocks*16*d.bits:]
		d.literal = d.literal[n:]
		out = out[blocks*128:]
	}
	if len(out) != 0 {
		d.decodeGo(out)
	}
}
