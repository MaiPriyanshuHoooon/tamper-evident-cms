package auditor

import (
	"context"
	"testing"
	"time"
)

// M6 audit A3: a read of storage that hangs does not return when the run's time is over; the run is left behind.
func TestWithin_ARunThatDoesNotReturnIsLeftBehind_M6_A3(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	done := make(chan error, 1)
	go func() {
		done <- within(context.Background(), 10*time.Millisecond, 10*time.Millisecond, func(context.Context) error {
			<-block
			return nil
		})
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("no error for a run that did not return")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the run was waited for")
	}
}
