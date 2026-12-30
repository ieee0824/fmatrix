//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe)

package indexpanel

// NineZero is a packing policy. The resulting reader is NineSeed,
// with fewer or no shared endpoints needing a numerical correction.
const NineZero NineMode = NineSeed + 1

func nineZeroIndex(d []byte, at, width, count int) int {
	for j := range count {
		var x byte
		for _, v := range d[at : at+width] {
			x |= v
		}
		if x == 0 {
			return j
		}
		at += width
	}
	return -1
}

func nineExchange(v, z byte) byte {
	if v == 0 {
		return z
	}
	if v == z {
		return 0
	}
	return v
}

// Both full tables contain an actual zero mask. Map that entry to
// logical ID 0 in each table and turn off both numerical shifts. A
// full table has zero old pitch displacement, including added IDs.
func nineUseZero(d []byte, rows, m, n int) {
	var masks, recipes, width [10]int
	at := relayHeader + n*relayMeta
	for h := range n {
		j := relayHeader + h*relayMeta
		width[h] = (int(d[j]) + 7) / 8
		masks[h] = at + 8*width[h]
		at = masks[h] + (1+int(d[j+1]))*width[h]
	}
	at = (at + 1) &^ 1
	for h := range 9 {
		recipes[h] = at
		at += 2 * int(d[relayHeader+h*relayMeta+3])
	}
	for r := 0; r < 8; r += 2 {
		flag := relayHeader + (r+1)*relayMeta + 2
		if d[flag] == 0 {
			continue
		}
		var zero [2]int
		for k := range 2 {
			h := r + k
			zero[k] = nineZeroIndex(d, masks[h], width[h], 1+int(d[relayHeader+h*relayMeta+1]))
		}
		if zero[0] < 0 || zero[1] < 0 {
			continue
		}
		d[flag] = 0
		for k, z := range zero {
			if z == 0 {
				continue
			}
			h := r + k
			pos := masks[h]
			for j := range width[h] {
				x, y := pos+j, pos+j+z*width[h]
				d[x], d[y] = d[y], d[x]
			}
			for j := range int(d[relayHeader+h*relayMeta+3]) {
				i := recipes[h] + j*2
				d[i] = nineExchange(d[i], byte(z))
			}
		}
		if zero[0] == 0 && zero[1] == 0 {
			continue
		}
		for j := rows + r; j < rows+9*m; j += 9 {
			d[j] = nineExchange(d[j], byte(zero[0]))
			d[j+1] = nineExchange(d[j+1], byte(zero[1]))
		}
	}
}
