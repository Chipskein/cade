package testfakes

import (
	"errors"
	"io"
	"sync"

	"github.com/chipskein/cade/internal/localsocket"
)

// FakeLocalEndpoint is a localsocket.Endpoint in memory. Its zero value has
// no listener.
type FakeLocalEndpoint struct {
	mutex    sync.Mutex
	listener *fakeLocalListener
}

// Listen replaces any earlier listener.
func (e *FakeLocalEndpoint) Listen() (localsocket.Listener, error) {
	e.mutex.Lock()
	defer e.mutex.Unlock()
	e.listener = &fakeLocalListener{waiting: make(chan localsocket.Conn), closed: make(chan struct{})}
	return e.listener, nil
}

// Dial connects to the current listener.
func (e *FakeLocalEndpoint) Dial() (localsocket.Conn, error) {
	e.mutex.Lock()
	listener := e.listener
	e.mutex.Unlock()
	if listener == nil {
		return nil, localsocket.ErrNoListener
	}
	client, server := connectedFakes()
	select {
	case listener.waiting <- server:
		return client, nil
	case <-listener.closed:
		return nil, localsocket.ErrNoListener
	}
}

type fakeLocalListener struct {
	waiting chan localsocket.Conn
	closed  chan struct{}
	once    sync.Once
}

func (l *fakeLocalListener) Accept() (localsocket.Conn, error) {
	select {
	case conn := <-l.waiting:
		return conn, nil
	case <-l.closed:
		return nil, errors.New("the fake listener is closed")
	}
}

func (l *fakeLocalListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

// fakeLocalConn reads what the other end writes.
type fakeLocalConn struct {
	*io.PipeReader
	out *io.PipeWriter
}

func connectedFakes() (client, server localsocket.Conn) {
	fromClient, toServer := io.Pipe()
	fromServer, toClient := io.Pipe()
	return fakeLocalConn{fromServer, toServer}, fakeLocalConn{fromClient, toClient}
}

func (c fakeLocalConn) Write(message []byte) (int, error) { return c.out.Write(message) }

func (c fakeLocalConn) Close() error {
	return errors.Join(c.PipeReader.Close(), c.out.Close())
}
