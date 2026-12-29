package sshlink

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"
)

const sshProgram = "ssh"

// exitWait bounds how long an ssh whose input ended may take to leave.
const exitWait = 10 * time.Second

// ExecStarter runs the system's ssh, which asks for passwords and unknown
// hosts on the terminal itself.
type ExecStarter struct {
	// Stderr shows what ssh and the other cade say.
	Stderr io.Writer
}

// Start runs ssh with args; cancelling ctx ends it.
func (e ExecStarter) Start(ctx context.Context, args []string) (Process, error) {
	command := exec.CommandContext(ctx, sshProgram, args...)
	command.Stderr = e.Stderr
	command.WaitDelay = exitWait
	in, inErr := command.StdinPipe()
	out, outErr := command.StdoutPipe()
	if err := errors.Join(inErr, outErr); err != nil {
		return nil, fmt.Errorf("prepare %s: %w", sshProgram, err)
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", sshProgram, err)
	}
	return &execProcess{Reader: out, WriteCloser: in, command: command}, nil
}

type execProcess struct {
	io.Reader
	io.WriteCloser
	command *exec.Cmd
}

func (p *execProcess) Close() error {
	closeErr := p.WriteCloser.Close()
	stuck := time.AfterFunc(exitWait, func() { _ = p.command.Process.Kill() })
	defer stuck.Stop()
	// What is left unread would keep ssh from ending.
	_, _ = io.Copy(io.Discard, p.Reader)
	err := p.command.Wait()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return ExitError{Code: exit.ExitCode()}
	}
	return errors.Join(err, closeErr)
}
