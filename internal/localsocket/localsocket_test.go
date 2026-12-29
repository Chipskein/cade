package localsocket

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/privatefile"
)

// blockedCallLimit is how long a call Close should end may take to return.
const blockedCallLimit = 5 * time.Second

func listenForTest(t *testing.T, endpoint PathEndpoint) Listener {
	t.Helper()
	listener, err := endpoint.Listen()
	if err != nil {
		t.Fatalf("listen on %q: %v", endpoint, err)
	}
	return listener
}

// testEndpoint avoids t.TempDir, whose path on macOS passes the ~100 bytes a
// socket's may have.
func testEndpoint(t *testing.T) PathEndpoint {
	t.Helper()
	directory, err := os.MkdirTemp("", "cade")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(directory) })
	return PathEndpoint(filepath.Join(directory, "d.sock"))
}

// connectedPair returns both ends of one conversation.
func connectedPair(t *testing.T) (client, server Conn) {
	t.Helper()
	endpoint := testEndpoint(t)
	listener := listenForTest(t, endpoint)
	t.Cleanup(func() { listener.Close() })
	accepted := make(chan Conn, 1)
	go func() {
		conn, _ := listener.Accept()
		accepted <- conn
	}()
	client, err := endpoint.Dial()
	if err != nil {
		t.Fatal(err)
	}
	server = <-accepted
	if server == nil {
		t.Fatal("expected an accepted connection, got none")
	}
	t.Cleanup(func() { client.Close(); server.Close() })
	return client, server
}

func writeLine(t *testing.T, conn Conn, line string) {
	if _, err := io.WriteString(conn, line+"\n"); err != nil {
		t.Errorf("write %d bytes: %v", len(line), err)
	}
}

func returnsInTime(t *testing.T, call func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- call() }()
	select {
	case err := <-done:
		return err
	case <-time.After(blockedCallLimit):
		t.Fatal("the call did not return after Close")
		return nil
	}
}

func TestBothEndsReadWhatTheOtherWrites(t *testing.T) {
	client, server := connectedPair(t)
	long := strings.Repeat("evidência ", 100_000)
	go writeLine(t, client, long)
	if got, err := bufio.NewReader(server).ReadString('\n'); err != nil || got != long+"\n" {
		t.Fatalf("server read %d bytes (err %v), want %d", len(got), err, len(long)+1)
	}
	go writeLine(t, server, "ok")
	if got, err := bufio.NewReader(client).ReadString('\n'); err != nil || got != "ok\n" {
		t.Fatalf("client read %q (err %v), want ok", got, err)
	}
}

func TestClosingOneEndEndsTheOthersRead(t *testing.T) {
	client, server := connectedPair(t)
	go client.Close()
	err := returnsInTime(t, func() error { _, err := server.Read(make([]byte, 1)); return err })
	if err == nil {
		t.Fatal("expected the read to fail once the client closed")
	}
}

func TestDialWithoutListener(t *testing.T) {
	if _, err := testEndpoint(t).Dial(); !errors.Is(err, ErrNoListener) {
		t.Fatalf("expected ErrNoListener, got %v", err)
	}
}

func TestCloseEndsAcceptAndRefusesDials(t *testing.T) {
	endpoint := testEndpoint(t)
	listener := listenForTest(t, endpoint)
	accepting := make(chan struct{})
	go func() { <-accepting; listener.Close() }()
	err := returnsInTime(t, func() error { close(accepting); _, err := listener.Accept(); return err })
	if err == nil {
		t.Fatal("expected Accept to fail after Close")
	}
	if _, err := endpoint.Dial(); !errors.Is(err, ErrNoListener) {
		t.Fatalf("expected ErrNoListener after Close, got %v", err)
	}
}

func TestSocketIsOwnerOnly(t *testing.T) {
	if !privatefile.ModesEnforced {
		t.Skip("no file modes here")
	}
	endpoint := testEndpoint(t)
	defer listenForTest(t, endpoint).Close()
	info, err := os.Stat(string(endpoint))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("expected mode 600, got %v (err %v)", info.Mode(), err)
	}
}
