//go:build arm.6 && armprobe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe && !zeroprobe && !purego

package indexpanel

var threadChecked bool

// CheckThreadARM exercises block boundaries and framing outside timing.
func CheckThreadARM() bool {
	if !threadChecked {
		threadChecked = threadCheckPlans()
	}
	return threadChecked
}
