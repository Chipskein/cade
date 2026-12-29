// Package localsocket carries bytes between two cade processes of the same
// user on this machine (#109). It calls the system directly instead of using
// Go's net package, which would link network code into the binary, against
// what PRIVACY promises.
package localsocket

import (
	"errors"
	"io"
)

// ErrNoListener means nothing listens at the address: no process ever did,
// or the one that did ended without cleaning up.
var ErrNoListener = errors.New("nothing listens on the local socket")

// ErrUnsupported means this platform has no local socket cade can use.
var ErrUnsupported = errors.New("local sockets are not supported on this platform")

// Conn is one open conversation. Close ends a Read blocked on it.
type Conn interface {
	io.ReadWriteCloser
}

// Listener accepts conversations. Close ends a blocked Accept.
type Listener interface {
	Accept() (Conn, error)
	Close() error
}

// Endpoint listens on and connects to one address.
type Endpoint interface {
	// Listen replaces what a crashed process left at the address, so the
	// caller must already hold the lock that makes it the only listener.
	Listen() (Listener, error)
	// Dial connects at once or fails with ErrNoListener.
	Dial() (Conn, error)
}

// PathEndpoint is the Endpoint named by a path. Its directory must be the
// user's alone.
//
//	conn, err := localsocket.PathEndpoint("/home/me/.local/state/cade/daemon.sock").Dial()
type PathEndpoint string
