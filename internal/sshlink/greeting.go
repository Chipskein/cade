package sshlink

import (
	"bytes"
	"errors"
	"fmt"
	"io"
)

// greeting is a line the answering cade writes before the sync itself. What
// the shell of the other computer prints before it is skipped.
type greeting string

const (
	greetingReady    greeting = "cade-sync: ready"
	greetingNeedsKey greeting = "cade-sync: needs the recovery key"
)

// maxGreetingNoise is how much a shell may print before cade does, and
// maxKeyLine how long a typed key may be.
const (
	maxGreetingNoise = 64 << 10
	maxKeyLine       = 1 << 10
)

// ErrNoGreeting means what answered is not a cade that can sync.
var ErrNoGreeting = errors.New("the other computer did not answer as cade does; its cade may be older than 0.3.0")

var errLineTooLong = errors.New("line too long")

// SayReady tells the calling cade that the sync starts right after.
func SayReady(out io.Writer) error { return greetingReady.write(out) }

// AskRecoveryKey asks the calling cade for the key of this database, which
// its user types; it crosses inside ssh.
func AskRecoveryKey(connection io.ReadWriter) (string, error) {
	if err := greetingNeedsKey.write(connection); err != nil {
		return "", err
	}
	line, err := readLine(connection, maxKeyLine)
	if err != nil {
		return "", fmt.Errorf("receive the recovery key: %w", err)
	}
	return line, nil
}

func (g greeting) write(out io.Writer) error {
	if _, err := io.WriteString(out, string(g)+"\n"); err != nil {
		return fmt.Errorf("greet the other cade: %w", err)
	}
	return nil
}

func awaitReady(process Process, recoveryKey func() (string, error)) error {
	for budget := maxGreetingNoise; budget > 0; {
		line, err := readLine(process, budget)
		if err != nil {
			return errors.Join(ErrNoGreeting, err)
		}
		budget -= len(line) + 1
		switch greeting(line) {
		case greetingReady:
			return nil
		case greetingNeedsKey:
			if err := sendKey(process, recoveryKey); err != nil {
				return err
			}
		}
	}
	return ErrNoGreeting
}

func sendKey(process Process, recoveryKey func() (string, error)) error {
	key, err := recoveryKey()
	if err != nil {
		return err
	}
	if _, err := io.WriteString(process, key+"\n"); err != nil {
		return fmt.Errorf("send the recovery key: %w", err)
	}
	return nil
}

// readLine reads one byte at a time: what follows the line belongs to the
// sync, which reads the connection itself.
func readLine(in io.Reader, limit int) (string, error) {
	var line bytes.Buffer
	next := make([]byte, 1)
	for line.Len() < limit {
		if _, err := io.ReadFull(in, next); err != nil {
			return "", err
		}
		if next[0] == '\n' {
			return string(bytes.TrimRight(line.Bytes(), "\r")), nil
		}
		line.WriteByte(next[0])
	}
	return "", errLineTooLong
}
