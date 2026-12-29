//go:build windows

package winapi

import (
	"errors"
	"fmt"
	"os"
	"testing"
)

func testPipeName(t *testing.T) string {
	return fmt.Sprintf(`\\.\pipe\cade-test-%d-%s`, os.Getpid(), t.Name())
}

func TestListenPipeRefusesANameAlreadyTaken(t *testing.T) {
	name := testPipeName(t)
	listener, err := ListenPipe(name)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if second, err := ListenPipe(name); err == nil {
		second.Close()
		t.Fatal("expected the second listener refused, got none")
	}
}

func TestDialPipeWithoutListener(t *testing.T) {
	if _, err := DialPipe(testPipeName(t)); !errors.Is(err, ErrNoPipe) {
		t.Fatalf("expected ErrNoPipe, got %v", err)
	}
}
