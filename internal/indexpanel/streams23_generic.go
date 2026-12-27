//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe && streams23probe && (!arm || !arm.6 || purego))

package indexpanel

func (*Stream23Plan) stream23Native([]int32, []int8) int { return 0 }
