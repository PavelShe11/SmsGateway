package webhook

import (
	"testing"
	"time"
)

func TestWorkerBatchRetrySchedule(t *testing.T) {
	if retryDelays[0] != 5*time.Second {
		t.Fatalf("first retry base = %v, want 5s", retryDelays[0])
	}
}
