package collector

import (
	"testing"
	"time"
)

func resetState(t *testing.T) {
	t.Helper()
	firstPassDone.Store(false)
	lastCollection.Store(0)
	passRunning.Store(false)
	t.Cleanup(func() { firstPassDone.Store(false); lastCollection.Store(0); passRunning.Store(false) })
}

func TestStatusStartingUntilFirstPassEnds(t *testing.T) {
	resetState(t)
	if s := GetStatus(); s.State != "starting" || s.LastCollection != nil {
		t.Fatalf("before first pass: %+v", s)
	}

	// A timed-out first pass ends the startup phase but records no completed collection.
	release := make(chan struct{})
	runPass(10*time.Millisecond, func() { <-release })
	if s := GetStatus(); s.State != "ready" || s.LastCollection != nil {
		t.Fatalf("after timed-out pass: %+v", s)
	}
	close(release)
	waitIdle(t)

	runPass(time.Second, func() {})
	if s := GetStatus(); s.LastCollection == nil {
		t.Fatalf("after completed pass: %+v", s)
	}
}

func TestPassesDoNotOverlap(t *testing.T) {
	resetState(t)
	release := make(chan struct{})
	runPass(10*time.Millisecond, func() { <-release }) // times out but keeps running

	ran := false
	runPass(time.Second, func() { ran = true })
	if ran {
		t.Fatal("second pass started while the first was still running")
	}

	close(release)
	waitIdle(t)
	runPass(time.Second, func() { ran = true })
	if !ran {
		t.Fatal("pass after the slow one finished did not run")
	}
}

func waitIdle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for passRunning.Load() {
		if time.Now().After(deadline) {
			t.Fatal("pass did not finish")
		}
		time.Sleep(time.Millisecond)
	}
}
