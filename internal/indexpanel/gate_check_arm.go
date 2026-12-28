//go:build arm.6 && armprobe && gateprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && !purego && !zeroprobe

package indexpanel

var gateChecked bool

func CheckGateARM() bool {
	if !gateChecked {
		gateChecked = checkQuadScans(gateScans[:], false)
	}
	return gateChecked
}
