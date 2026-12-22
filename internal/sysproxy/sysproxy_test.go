package sysproxy

import "testing"

func TestRestoreNil(t *testing.T) {
	if err := Restore(nil); err != nil {
		t.Fatalf("Restore(nil) = %v", err)
	}
	if err := Restore(&Snapshot{}); err != nil {
		t.Fatalf("Restore(empty) = %v", err)
	}
}
