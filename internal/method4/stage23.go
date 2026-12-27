//go:build arm.6 && armprobe && digitprobe && paintprobe && zerofastprobe && rows23probe && switch23probe && switch23intoprobe && stage23probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var Stage23Names = [...]string{"one", "dp128", "chunk-one", "chunk-dp", "word-one", "word-dp", "reg-one", "reg-dp", "pred24", "reg-pred"}

func PrepareStage23(id int, a []int8, m, k int) (Plan, error) {
	if k != 128 || id < 0 || id >= len(Stage23Names) || m < 1 || len(a)%128 != 0 || len(a)/128 != m {
		return nil, indexpanel.ErrShape
	}
	if id == 8 {
		return indexpanel.PackRows23(a, m, k, indexpanel.Rows23Pred)
	}
	if id == 9 {
		return indexpanel.PackStagePred23(a, m, k)
	}
	mode := indexpanel.Switch23One
	if id&1 != 0 {
		mode = indexpanel.Switch23DP128
	}
	if id < 2 {
		return indexpanel.PackSwitch23(a, m, k, mode)
	}
	buffer := make([]byte, indexpanel.Switch23Capacity(m))
	var p indexpanel.Switch23Plan
	var err error
	if id < 4 {
		p, err = indexpanel.PackSwitch23Into(buffer, a, m, k, mode)
	} else {
		p, err = indexpanel.PackStage23Into(buffer, a, m, k, mode, id >= 6)
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}
