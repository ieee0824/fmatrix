//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe && (!arm || !arm.6 || purego))

package indexpanel

func (*Rows23Plan) rows23Native([]int32, []int8) int { return 0 }
