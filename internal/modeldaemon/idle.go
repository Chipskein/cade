package modeldaemon

import (
	"sync"
	"time"
)

// AfterFunc runs expire once wait has passed, unless cancel is called first.
type AfterFunc func(wait time.Duration, expire func()) (cancel func())

// SystemAfterFunc is AfterFunc on the real clock.
func SystemAfterFunc(wait time.Duration, expire func()) func() {
	timer := time.AfterFunc(wait, expire)
	return func() { timer.Stop() }
}

// idleWatch ends the daemon after limit without an ask; a limit of 0 never
// does.
type idleWatch struct {
	limit  time.Duration
	after  AfterFunc
	expire func()

	mutex  sync.Mutex
	active int
	// round tells a wait that was cancelled just as it ended from the
	// current one.
	round  int
	cancel func()
}

// begin holds the daemon up for an ask, waiting ones included.
func (w *idleWatch) begin() {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.active++
	w.round++
	if w.cancel != nil {
		w.cancel()
		w.cancel = nil
	}
}

// end lets the wait start once no ask is left.
func (w *idleWatch) end() {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.active--
	w.waitWhenIdle()
}

// start begins the first wait, before any ask.
func (w *idleWatch) start() {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.waitWhenIdle()
}

func (w *idleWatch) waitWhenIdle() {
	if w.active > 0 || w.limit <= 0 {
		return
	}
	round := w.round
	w.cancel = w.after(w.limit, func() { w.expireRound(round) })
}

func (w *idleWatch) expireRound(round int) {
	w.mutex.Lock()
	current := w.active == 0 && w.round == round
	w.mutex.Unlock()
	if current {
		w.expire()
	}
}
