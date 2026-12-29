//go:build windows

package winapi

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrNoPipe means no process listens on the named pipe.
var ErrNoPipe = errors.New("no process listens on the named pipe")

// ErrPipeOwner means the pipe belongs to another user, who could have taken
// the name to read what cade sends.
var ErrPipeOwner = errors.New("the named pipe belongs to another user")

const (
	pipeBufferBytes  = 64 << 10
	pipeMode         = windows.PIPE_TYPE_BYTE | windows.PIPE_READMODE_BYTE | windows.PIPE_REJECT_REMOTE_CLIENTS
	pipeOpenMode     = windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_OVERLAPPED
	manualResetEvent = 1
)

// A listener makes the next instance of the pipe right after a client takes
// one, so a busy pipe is free again within a few of these waits.
const (
	busyPipeWait     = 10 * time.Millisecond
	busyPipeAttempts = 50
)

// PipeListener accepts clients of one named pipe.
type PipeListener struct {
	name    string
	closed  windows.Handle
	closing sync.Once
	// next is the instance the next client connects to.
	next windows.Handle
}

// ListenPipe creates the pipe called name for this user only, and fails if
// it exists: whoever creates it first sets who may connect.
//
//	listener, err := winapi.ListenPipe(`\\.\pipe\cade-1f2e`)
func ListenPipe(name string) (*PipeListener, error) {
	first, err := createPipeInstance(name, windows.FILE_FLAG_FIRST_PIPE_INSTANCE)
	if err != nil {
		return nil, err
	}
	closed, err := windows.CreateEvent(nil, manualResetEvent, 0, nil)
	if err != nil {
		closePipe(first)
		return nil, fmt.Errorf("create the event that closes %q: %w", name, err)
	}
	return &PipeListener{name: name, closed: closed, next: first}, nil
}

// Accept waits for a client, or for Close.
func (l *PipeListener) Accept() (*os.File, error) {
	if err := l.waitClient(); err != nil {
		return nil, fmt.Errorf("accept on the pipe %q: %w", l.name, err)
	}
	taken := l.next
	next, err := createPipeInstance(l.name, 0)
	if err != nil {
		closePipe(taken)
		return nil, err
	}
	l.next = next
	return os.NewFile(uintptr(taken), l.name), nil
}

// Close ends a waiting Accept, and any later one.
func (l *PipeListener) Close() error {
	var err error
	l.closing.Do(func() { err = windows.SetEvent(l.closed) })
	return err
}

// waitClient returns once a client is connected to l.next. When the
// listener closes it gives the instance back, so the name is free again.
func (l *PipeListener) waitClient() error {
	connected, err := windows.CreateEvent(nil, manualResetEvent, 0, nil)
	if err != nil {
		return err
	}
	defer closePipe(connected)
	overlapped := &windows.Overlapped{HEvent: connected}
	err = windows.ConnectNamedPipe(l.next, overlapped)
	if errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
		return nil
	}
	if err != nil && !errors.Is(err, windows.ERROR_IO_PENDING) {
		return err
	}
	return l.waitConnected(overlapped)
}

func (l *PipeListener) waitConnected(overlapped *windows.Overlapped) error {
	// The closing event comes first: it wins when both are set.
	event, err := windows.WaitForMultipleObjects([]windows.Handle{l.closed, overlapped.HEvent}, false, windows.INFINITE)
	if err != nil {
		return err
	}
	var transferred uint32
	if event != windows.WAIT_OBJECT_0 {
		return windows.GetOverlappedResult(l.next, overlapped, &transferred, true)
	}
	// Windows writes to overlapped until the cancelled call ends; its
	// result, a cancellation, says nothing new.
	_ = windows.CancelIoEx(l.next, overlapped)
	_ = windows.GetOverlappedResult(l.next, overlapped, &transferred, true)
	closePipe(l.next)
	l.next = windows.InvalidHandle
	return os.ErrClosed
}

// DialPipe connects to the pipe called name, or fails with ErrNoPipe.
//
//	conn, err := winapi.DialPipe(`\\.\pipe\cade-1f2e`)
func DialPipe(name string) (*os.File, error) {
	handle, err := openFreePipe(name)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil, ErrNoPipe
	}
	if err != nil {
		return nil, fmt.Errorf("open the pipe %q: %w", name, err)
	}
	if err := checkPipeOwner(handle); err != nil {
		closePipe(handle)
		return nil, fmt.Errorf("check the owner of the pipe %q: %w", name, err)
	}
	return os.NewFile(uintptr(handle), name), nil
}

func openFreePipe(name string) (windows.Handle, error) {
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	for attempt := 1; ; attempt++ {
		// SECURITY_IDENTIFICATION: the server may not act as this user.
		handle, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) || attempt == busyPipeAttempts {
			return handle, err
		}
		time.Sleep(busyPipeWait)
	}
}

// createPipeInstance makes one instance of the pipe, owned by and open to
// this user only.
func createPipeInstance(name string, extraMode uint32) (windows.Handle, error) {
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, fmt.Errorf("pipe name %q, expected no NUL byte: %w", name, err)
	}
	security, err := ownerOnlySecurity()
	if err != nil {
		return 0, err
	}
	handle, err := windows.CreateNamedPipe(path, pipeOpenMode|extraMode, pipeMode,
		windows.PIPE_UNLIMITED_INSTANCES, pipeBufferBytes, pipeBufferBytes, 0, security)
	if err != nil {
		return 0, fmt.Errorf("create the pipe %q: %w", name, err)
	}
	return handle, nil
}

func ownerOnlySecurity() (*windows.SecurityAttributes, error) {
	user, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	// Owner: the user. Access: protected from inheritance, all to the user.
	descriptor, err := windows.SecurityDescriptorFromString(fmt.Sprintf("O:%[1]sD:P(A;;GA;;;%[1]s)", user))
	if err != nil {
		return nil, fmt.Errorf("build the owner-only access list: %w", err)
	}
	attributes := &windows.SecurityAttributes{SecurityDescriptor: descriptor}
	attributes.Length = uint32(unsafe.Sizeof(*attributes))
	return attributes, nil
}

func checkPipeOwner(handle windows.Handle) error {
	user, err := currentUserSID()
	if err != nil {
		return err
	}
	descriptor, err := windows.GetSecurityInfo(handle, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := descriptor.Owner()
	if err != nil {
		return err
	}
	if !owner.Equals(user) {
		return ErrPipeOwner
	}
	return nil
}

func currentUserSID() (*windows.SID, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("read this process's user: %w", err)
	}
	return user.User.Sid, nil
}

// closePipe closes a handle nothing uses any more: a failed close leaves
// nothing to undo or report.
func closePipe(handle windows.Handle) {
	_ = windows.CloseHandle(handle)
}
