package collector

import (
	"testing"
	"time"
)

func TestStatusStartingUntilFirstPassEnds(t *testing.T) {
	firstPassDone.Store(false)
	lastCollection.Store(0)
	t.Cleanup(func() { firstPassDone.Store(false); lastCollection.Store(0) })

	if s := GetStatus(); s.State != "starting" || s.LastCollection != nil {
		t.Fatalf("before first pass: %+v", s)
	}

	// A timed-out first pass ends the startup phase but records no completed collection.
	release := make(chan struct{})
	defer close(release)
	runPass(10*time.Millisecond, func() { <-release })
	if s := GetStatus(); s.State != "ready" || s.LastCollection != nil {
		t.Fatalf("after timed-out pass: %+v", s)
	}

	runPass(time.Second, func() {})
	if s := GetStatus(); s.LastCollection == nil {
		t.Fatalf("after completed pass: %+v", s)
	}
}
