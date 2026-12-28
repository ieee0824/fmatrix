//go:build arm.6 && !purego

package tritfew

import "testing"

func TestGuardARM(t *testing.T) {
	if !CheckGuardARM() {
		t.Fatal("packed occupancy")
	}
}
