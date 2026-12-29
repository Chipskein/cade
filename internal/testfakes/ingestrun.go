package testfakes

import (
	"slices"
	"sync"

	"github.com/chipskein/cade/internal/ingestrun"
	"github.com/chipskein/cade/internal/procctl"
)

// FakeRunStateFile keeps the ingest state in memory and every write made.
type FakeRunStateFile struct {
	State  ingestrun.State
	Found  bool
	Writes []ingestrun.State
}

func (f *FakeRunStateFile) Read() (ingestrun.State, bool, error) {
	return f.State, f.Found, nil
}

func (f *FakeRunStateFile) Write(state ingestrun.State) error {
	f.State, f.Found = state, true
	f.Writes = append(f.Writes, state)
	return nil
}

// FakeIngestLock is held when Held is set, and counts acquisitions and
// releases.
type FakeIngestLock struct {
	mutex    sync.Mutex
	Held     bool
	Acquired int
	Released int
}

func (l *FakeIngestLock) Acquire() (func(), error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.Held {
		return nil, ingestrun.ErrLocked
	}
	l.Held = true
	l.Acquired++
	return func() {
		l.mutex.Lock()
		defer l.mutex.Unlock()
		l.Held = false
		l.Released++
	}, nil
}

// IsHeld reads Held while another goroutine may change it, as a daemon in
// the same test does.
func (l *FakeIngestLock) IsHeld() bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.Held
}

// FakeProcesses answers Alive from AlivePIDs and records what was asked.
type FakeProcesses struct {
	AlivePIDs       []int
	Terminated      []int
	Paused          []int
	Continued       []int
	Started         []procctl.DetachedCommand
	StartedPID      int
	PriorityLowered bool
	PriorityError   error
}

func (p *FakeProcesses) Alive(pid int) bool { return slices.Contains(p.AlivePIDs, pid) }

func (p *FakeProcesses) Terminate(pid int) error {
	p.Terminated = append(p.Terminated, pid)
	return nil
}

func (p *FakeProcesses) Pause(pid int) error {
	p.Paused = append(p.Paused, pid)
	return nil
}

func (p *FakeProcesses) Continue(pid int) error {
	p.Continued = append(p.Continued, pid)
	return nil
}

func (p *FakeProcesses) StartDetached(command procctl.DetachedCommand) (int, error) {
	p.Started = append(p.Started, command)
	return p.StartedPID, nil
}

func (p *FakeProcesses) LowerPriority() error {
	p.PriorityLowered = true
	return p.PriorityError
}

// FakeStopRequests keeps the stop request in memory and counts the asks
// and clears. The run's watcher reads it from another goroutine, hence
// the lock.
type FakeStopRequests struct {
	mutex     sync.Mutex
	Requested bool
	Asks      int
	Clears    int
}

func (r *FakeStopRequests) Ask() error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.Requested = true
	r.Asks++
	return nil
}

func (r *FakeStopRequests) Asked() bool {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return r.Requested
}

func (r *FakeStopRequests) Clear() error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.Requested = false
	r.Clears++
	return nil
}
