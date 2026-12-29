// Package sshlink reaches the cade of another computer through the ssh the
// user already has (#124): cade opens no connection of its own here, and
// knows no password or key of the user.
package sshlink

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// DefaultCommand is cade as an ssh session finds it.
const DefaultCommand = "cade"

// answerArguments make the other cade answer a sync on its stdin and stdout.
const answerArguments = " sync answer"

// Process is a program under way: what it writes is read, and the other way
// round.
type Process interface {
	io.Reader
	io.Writer
	// Close ends its input and waits for it to exit.
	Close() error
}

// Starter runs ssh; ExecStarter is the real one.
type Starter interface {
	Start(ctx context.Context, args []string) (Process, error)
}

// Target is where the other cade is.
type Target struct {
	// Destination is what the user gives ssh: a host, user@host or an alias
	// of ~/.ssh/config.
	Destination string
	// Command runs cade there, read by that computer's shell; empty uses
	// DefaultCommand.
	Command string
}

// ErrBadDestination means ssh would take the destination for an option, one
// of which runs any command here.
var ErrBadDestination = errors.New("invalid ssh destination")

// ExitError is ssh, or the cade it ran, ending with a failure code.
type ExitError struct{ Code int }

func (e ExitError) Error() string { return fmt.Sprintf("ssh ended with code %d", e.Code) }

// Exit codes with one meaning each.
const (
	exitCommandNotFound = 127
	exitNoConnection    = 255
)

// CommandNotFound reports that the other computer has no such command in the
// PATH of an ssh session, shorter than the one of its terminal.
func (e ExitError) CommandNotFound() bool { return e.Code == exitCommandNotFound }

// NoConnection reports that ssh did not get in; it has already said why.
func (e ExitError) NoConnection() bool { return e.Code == exitNoConnection }

// Dial starts the other cade and waits until it is ready to sync. When its
// database is encrypted and its key locked, recoveryKey is asked for it.
//
//	process, err := sshlink.Dial(ctx, sshlink.ExecStarter{Stderr: os.Stderr}, sshlink.Target{Destination: "notebook"}, askKey)
func Dial(ctx context.Context, starter Starter, target Target, recoveryKey func() (string, error)) (Process, error) {
	args, err := target.arguments()
	if err != nil {
		return nil, err
	}
	process, err := starter.Start(ctx, args)
	if err != nil {
		return nil, err
	}
	if err := awaitReady(process, recoveryKey); err != nil {
		// Why it exited says more than the silence it left.
		var exit ExitError
		if closeErr := process.Close(); errors.As(closeErr, &exit) {
			return nil, closeErr
		}
		return nil, err
	}
	return process, nil
}

func (t Target) arguments() ([]string, error) {
	if t.Destination == "" || strings.HasPrefix(t.Destination, "-") {
		return nil, fmt.Errorf("%w: %q, expected a host, user@host or a name from ~/.ssh/config", ErrBadDestination, t.Destination)
	}
	command := t.Command
	if command == "" {
		command = DefaultCommand
	}
	// -T: a terminal in between would change the bytes.
	return []string{"-T", "--", t.Destination, command + answerArguments}, nil
}
