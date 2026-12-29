package sshlink

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/testcheck"
)

// FakeProcess says Output, keeps what it was sent and ends with Exit.
type FakeProcess struct {
	Output io.Reader
	Sent   strings.Builder
	Exit   error
	Closed bool
}

func (p *FakeProcess) Read(b []byte) (int, error)  { return p.Output.Read(b) }
func (p *FakeProcess) Write(b []byte) (int, error) { return p.Sent.Write(b) }
func (p *FakeProcess) Close() error                { p.Closed = true; return p.Exit }

// FakeStarter hands out Process and keeps the arguments.
type FakeStarter struct {
	Process *FakeProcess
	Args    []string
}

func (s *FakeStarter) Start(_ context.Context, args []string) (Process, error) {
	s.Args = args
	return s.Process, nil
}

func answering(output string) *FakeStarter {
	return &FakeStarter{Process: &FakeProcess{Output: strings.NewReader(output)}}
}

func noKey() (string, error) { return "", errors.New("no key expected") }

func TestDialRunsTheOtherCadeAndLeavesTheSyncUnread(t *testing.T) {
	starter := answering("Welcome!\r\n" + string(greetingReady) + "\nTHE SYNC")
	process, err := Dial(context.Background(), starter, Target{Destination: "ana@notebook"}, noKey)
	testcheck.NoError(t, err)
	if want := []string{"-T", "--", "ana@notebook", "cade sync answer"}; !slices.Equal(starter.Args, want) {
		t.Fatalf("expected ssh %q, got %q", want, starter.Args)
	}
	if rest, _ := io.ReadAll(process); string(rest) != "THE SYNC" {
		t.Fatalf("expected the sync untouched, got %q", rest)
	}
}

func TestDialUsesTheCommandGiven(t *testing.T) {
	starter := answering(string(greetingReady) + "\n")
	_, err := Dial(context.Background(), starter, Target{Destination: "n", Command: "~/bin/cade"}, noKey)
	if err != nil || starter.Args[3] != "~/bin/cade sync answer" {
		t.Fatalf("expected the command given, got %q (err %v)", starter.Args, err)
	}
}

func TestDialRefusesADestinationSSHWouldTakeForAnOption(t *testing.T) {
	for _, destination := range []string{"", "-oProxyCommand=touch /tmp/x"} {
		starter := answering("")
		if _, err := Dial(context.Background(), starter, Target{Destination: destination}, noKey); !errors.Is(err, ErrBadDestination) || starter.Args != nil {
			t.Errorf("expected %q refused before ssh runs, got %v", destination, err)
		}
	}
}

func TestDialSendsTheRecoveryKeyWhenAsked(t *testing.T) {
	starter := answering(string(greetingNeedsKey) + "\n" + string(greetingReady) + "\n")
	_, err := Dial(context.Background(), starter, Target{Destination: "n"}, func() (string, error) { return "ABC-DEF", nil })
	if err != nil || starter.Process.Sent.String() != "ABC-DEF\n" {
		t.Fatalf("expected the key sent once, got %q (err %v)", starter.Process.Sent.String(), err)
	}
}

func TestDialSaysHowSSHEnded(t *testing.T) {
	starter := answering("")
	starter.Process.Exit = ExitError{Code: exitCommandNotFound}
	_, err := Dial(context.Background(), starter, Target{Destination: "n"}, noKey)
	var exit ExitError
	if !errors.As(err, &exit) || !exit.CommandNotFound() || exit.NoConnection() || !starter.Process.Closed {
		t.Fatalf("expected the exit code, got %v", err)
	}
}

func TestDialGivesUpOnWhatIsNotCade(t *testing.T) {
	for _, output := range []string{"hello\n", strings.Repeat("x", maxGreetingNoise+1), strings.Repeat("noise\n", maxGreetingNoise)} {
		if _, err := Dial(context.Background(), answering(output), Target{Destination: "n"}, noKey); !errors.Is(err, ErrNoGreeting) {
			t.Errorf("expected no greeting found in %.10q, got %v", output, err)
		}
	}
}

func TestAskRecoveryKeyReadsOneLine(t *testing.T) {
	process := &FakeProcess{Output: strings.NewReader("ABC\nTHE SYNC")}
	key, err := AskRecoveryKey(process)
	rest, _ := io.ReadAll(process)
	if err != nil || key != "ABC" || string(rest) != "THE SYNC" || process.Sent.String() != string(greetingNeedsKey)+"\n" {
		t.Fatalf("expected one line read, got %q then %q (err %v)", key, rest, err)
	}
}

// TestExecStarterTalksToTheProgram puts a script called ssh first in PATH.
func TestExecStarterTalksToTheProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for ssh is a shell script")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\necho '" + string(greetingReady) + "'\nread line\necho \"$2 $3 $line\"\nexit 3\n"
	testcheck.NoError(t, os.WriteFile(filepath.Join(dir, sshProgram), []byte(script), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	process, err := Dial(context.Background(), ExecStarter{Stderr: io.Discard}, Target{Destination: "notebook"}, noKey)
	testcheck.NoError(t, err)
	_, err = io.WriteString(process, "hi\n")
	testcheck.NoError(t, err)
	answer, err := readLine(process, maxKeyLine)
	if err != nil || answer != "-- notebook hi" {
		t.Fatalf("expected the program's answer, got %q (err %v)", answer, err)
	}
	if err := process.Close(); !errors.Is(err, ExitError{Code: 3}) {
		t.Fatalf("expected its exit code, got %v", err)
	}
}
