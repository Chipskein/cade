//go:build unix

package localsocket

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/chipskein/cade/internal/privatefile"
)

// Owner-only: whoever connects reads and writes the user's questions.
const (
	socketMode    = 0o600
	directoryMode = 0o700
)

// pendingConnections is how many `cade ask` may wait for the one being served.
const pendingConnections = 16

// Listen creates the socket, owner-only before it accepts anyone.
func (e PathEndpoint) Listen() (Listener, error) {
	path := string(e)
	if err := ownDirectory(filepath.Dir(path)); err != nil {
		return nil, err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("remove the old socket %q: %w", path, err)
	}
	fd, err := newSocket()
	if err != nil {
		return nil, err
	}
	if err := bindOwnerOnly(fd, path); err != nil {
		unix.Close(fd)
		return nil, err
	}
	return &socketListener{file: os.NewFile(uintptr(fd), path), path: path}, nil
}

// ownDirectory makes the socket's directory the user's alone: some systems
// ignore the mode of the socket itself.
func ownDirectory(directory string) error {
	if err := os.MkdirAll(directory, directoryMode); err != nil {
		return fmt.Errorf("create the socket directory %q: %w", directory, err)
	}
	if err := privatefile.Restrict(directory, directoryMode); err != nil {
		return fmt.Errorf("restrict the socket directory %q to %o: %w", directory, directoryMode, err)
	}
	return nil
}

// Dial connects to the socket.
func (e PathEndpoint) Dial() (Conn, error) {
	path := string(e)
	fd, err := newSocket()
	if err != nil {
		return nil, err
	}
	if err := unix.Connect(fd, &unix.SockaddrUnix{Name: path}); err != nil {
		unix.Close(fd)
		if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ECONNREFUSED) {
			return nil, ErrNoListener
		}
		return nil, fmt.Errorf("connect to the socket %q: %w", path, err)
	}
	return os.NewFile(uintptr(fd), path), nil
}

// newSocket is non-blocking, so os.NewFile hands it to Go's poller: a
// waiting Read holds no thread and Close ends it.
func newSocket() (int, error) {
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		return 0, fmt.Errorf("create a local socket: %w", err)
	}
	return fd, prepareDescriptor(fd)
}

func prepareDescriptor(fd int) error {
	unix.CloseOnExec(fd)
	if err := unix.SetNonblock(fd, true); err != nil {
		unix.Close(fd)
		return fmt.Errorf("make the local socket non-blocking: %w", err)
	}
	return nil
}

// bindOwnerOnly restricts the socket between bind and listen: until listen,
// every connection is refused.
func bindOwnerOnly(fd int, path string) error {
	if err := unix.Bind(fd, &unix.SockaddrUnix{Name: path}); err != nil {
		return fmt.Errorf("bind the socket %q (%d bytes; the system takes about 100): %w", path, len(path), err)
	}
	if err := os.Chmod(path, socketMode); err != nil {
		return fmt.Errorf("restrict the socket %q to %o: %w", path, socketMode, err)
	}
	if err := unix.Listen(fd, pendingConnections); err != nil {
		return fmt.Errorf("listen on the socket %q: %w", path, err)
	}
	return nil
}

type socketListener struct {
	file *os.File
	path string
}

// Accept waits for the next connection.
func (l *socketListener) Accept() (Conn, error) {
	raw, err := l.file.SyscallConn()
	if err != nil {
		return nil, fmt.Errorf("wait on the socket %q: %w", l.path, err)
	}
	var fd int
	var acceptErr error
	waitErr := raw.Read(func(listening uintptr) bool {
		fd, _, acceptErr = unix.Accept(int(listening))
		return !retryAccept(acceptErr)
	})
	if err := errors.Join(waitErr, acceptErr); err != nil {
		return nil, fmt.Errorf("accept on the socket %q: %w", l.path, err)
	}
	if err := prepareDescriptor(fd); err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), l.path), nil
}

// retryAccept is true when there was no connection to take, or it was gone
// before being taken.
func retryAccept(err error) bool {
	return errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) || errors.Is(err, unix.ECONNABORTED)
}

// Close removes the socket and stops accepting.
func (l *socketListener) Close() error {
	return errors.Join(os.Remove(l.path), l.file.Close())
}
