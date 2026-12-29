package localsocket

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/chipskein/cade/internal/winapi"
)

// pipeNamespace is where Windows keeps this machine's named pipes.
const pipeNamespace = `\\.\pipe\cade-`

// pipeNameBytes of the path's hash tell two endpoints apart.
const pipeNameBytes = 16

// Listen opens a named pipe: Windows drops it with the process, so a crash
// leaves nothing behind.
func (e PathEndpoint) Listen() (Listener, error) {
	listener, err := winapi.ListenPipe(e.pipeName())
	if err != nil {
		return nil, err
	}
	return pipeListener{listener}, nil
}

// Dial connects to the named pipe.
func (e PathEndpoint) Dial() (Conn, error) {
	conn, err := winapi.DialPipe(e.pipeName())
	if errors.Is(err, winapi.ErrNoPipe) {
		return nil, ErrNoListener
	}
	if err != nil {
		return nil, err
	}
	return conn, nil
}

// pipeName hashes the path, which holds the user's name: any program may
// list the pipes, and a name has no directories.
func (e PathEndpoint) pipeName() string {
	sum := sha256.Sum256([]byte(e))
	return pipeNamespace + hex.EncodeToString(sum[:pipeNameBytes])
}

type pipeListener struct {
	*winapi.PipeListener
}

// Accept waits for the next client.
func (l pipeListener) Accept() (Conn, error) {
	conn, err := l.PipeListener.Accept()
	if err != nil {
		return nil, err
	}
	return conn, nil
}
