package modeldaemon

import (
	"sync"
	"testing"
	"time"
)

// fakeTimers keeps every wait asked for; the test ends them.
type fakeTimers struct {
	mutex     sync.Mutex
	waits     []time.Duration
	expires   []func()
	cancelled int
}

func (f *fakeTimers) after(wait time.Duration, expire func()) func() {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.waits, f.expires = append(f.waits, wait), append(f.expires, expire)
	return func() {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		f.cancelled++
	}
}

// expireLast ends the last wait, or is false while that one is cancelled.
func (f *fakeTimers) expireLast() bool {
	f.mutex.Lock()
	pending := len(f.expires) > f.cancelled
	last := f.expires[len(f.expires)-1]
	f.mutex.Unlock()
	if pending {
		last()
	}
	return pending
}

func TestIdleWatchExpiresOnlyTheCurrentWait(t *testing.T) {
	timers, expired := &fakeTimers{}, 0
	watch := &idleWatch{limit: time.Minute, after: timers.after, expire: func() { expired++ }}
	watch.start()
	watch.begin()
	watch.begin()
	watch.end()
	if len(timers.waits) != 1 || timers.cancelled != 1 {
		t.Fatalf("expected no wait while an ask is left, got %d waits, %d cancelled", len(timers.waits), timers.cancelled)
	}
	watch.end()
	timers.expires[0]()
	if expired != 0 {
		t.Fatal("expected a wait cancelled too late to be ignored")
	}
	timers.expires[1]()
	if expired != 1 || timers.waits[1] != time.Minute {
		t.Fatalf("expected the wait of %v to expire once, got %d", timers.waits[1], expired)
	}
}

func TestIdleWatchWithoutLimitNeverWaits(t *testing.T) {
	timers := &fakeTimers{}
	watch := &idleWatch{after: timers.after}
	watch.start()
	watch.begin()
	watch.end()
	if len(timers.waits) != 0 {
		t.Fatalf("expected no wait with a limit of 0, got %v", timers.waits)
	}
}

func TestSystemAfterFuncRunsUnlessCancelled(t *testing.T) {
	ran := make(chan struct{})
	SystemAfterFunc(0, func() { close(ran) })
	<-ran
	SystemAfterFunc(time.Hour, func() { t.Error("expected the cancelled wait not to run") })()
}
