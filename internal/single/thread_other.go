//go:build !linux && !darwin

package single

import "time"

func threadCPU() time.Duration { return 0 }
