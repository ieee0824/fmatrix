//go:build !purego

package lowbit

const defaultStates = 16

//go:noescape
func decodeWords(dst *int8, table *ansTable, state *ansState, words *uint16, groups int) int

//go:noescape
func decodeWords8(dst *int8, table *ansTable, state *ansState, words *uint16, groups int) int

//go:noescape
func decodeWords16(dst *int8, table *ansTable, state *ansState, words *uint16, groups int) int

func (d *ansCursor) decode(out []int8, t *ansTable) {
	if len(out) == 0 {
		return
	}
	var n int
	if d.lanes == 16 {
		n = decodeWords16(&out[0], t, &d.state, &d.words[0], len(out)/16)
	} else if d.lanes == 8 {
		n = decodeWords8(&out[0], t, &d.state, &d.words[0], len(out)/8)
	} else {
		n = decodeWords(&out[0], t, &d.state, &d.words[0], len(out)/4)
	}
	d.words = d.words[n:]
}
