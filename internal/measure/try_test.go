package measure

import (
	"testing"
	"time"
)

func TestTryMeasuresALiveProcess(t *testing.T) {
	kib, err := Try("sleep 30", 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if kib <= 0 {
		t.Fatalf("pss = %d", kib)
	}
}

func TestTryRejectsAnEmptyCommand(t *testing.T) {
	if _, err := Try("  ", time.Second); err == nil {
		t.Fatal("expected an error")
	}
}
