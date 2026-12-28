package worker

import (
	"testing"
	"time"
)

func TestRetriesDelayDoubles(t *testing.T) {
	r := retries{}
	now := time.Now()

	want := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
	for i, w := range want {
		if got := r.failed("1", now); got != w {
			t.Errorf("failure %d: got %s, want %s", i+1, got, w)
		}
	}
}

func TestRetriesDelayIsCapped(t *testing.T) {
	r := retries{}
	now := time.Now()

	var delay time.Duration
	for range 100 {
		delay = r.failed("1", now)
	}
	if delay != orderRetryMax {
		t.Errorf("got %s, want %s", delay, orderRetryMax)
	}
}

func TestRetriesCanCheck(t *testing.T) {
	r := retries{}
	now := time.Now()

	if !r.canCheck("1", now) {
		t.Fatal("new order must be checked right away")
	}

	delay := r.failed("1", now)
	if r.canCheck("1", now.Add(delay-time.Millisecond)) {
		t.Error("order must not be checked before its pause ends")
	}
	if !r.canCheck("1", now.Add(delay)) {
		t.Error("order must be checked when its pause ends")
	}
}

func TestRetriesSucceededResets(t *testing.T) {
	r := retries{}
	now := time.Now()

	r.failed("1", now)
	r.failed("1", now)
	r.succeeded("1")

	if !r.canCheck("1", now) {
		t.Error("order must be checked right away after success")
	}
	if got := r.failed("1", now); got != orderRetryBase {
		t.Errorf("pause must start again from %s, got %s", orderRetryBase, got)
	}
}
