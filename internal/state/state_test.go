package state

import (
	"os"
	"testing"
)

func TestIsAlive(t *testing.T) {
	if !IsAlive(os.Getpid()) {
		t.Error("current process should be alive")
	}
	if IsAlive(-1) {
		t.Error("negative pid should not be alive")
	}
	if IsAlive(1 << 30) {
		t.Error("unused pid should not be alive")
	}
}
