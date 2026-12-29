package lanlink

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/testcheck"
)

var (
	desktop  = event.Computer{ID: "d", Name: "desktop"}
	notebook = event.Computer{ID: "n", Name: "notebook"}
)

func newLink(t *testing.T, seed byte) Link {
	t.Helper()
	identity, err := NewIdentity(bytes.Repeat([]byte{seed}, SeedSize))
	testcheck.NoError(t, err)
	return Link{Network: SystemNetwork{}, Identity: identity}
}

// listening answers on a free port of this computer.
func listening(t *testing.T, link Link) (*Listener, netip.AddrPort) {
	t.Helper()
	listener, err := link.Listen(t.Context(), 0)
	testcheck.NoError(t, err)
	t.Cleanup(func() { listener.Close() })
	bound, err := netip.ParseAddrPort(listener.inner.Addr().String())
	testcheck.NoError(t, err)
	return listener, netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), bound.Port())
}

func trusting(link Link) func([]byte) bool {
	return func(public []byte) bool { return bytes.Equal(public, link.Identity.PublicKey()) }
}

func TestPairedComputersTalk(t *testing.T) {
	caller, answerer := newLink(t, 1), newLink(t, 2)
	listener, address := listening(t, answerer)
	accepted := make(chan error, 1)
	go func() {
		conn, err := listener.Accept(t.Context(), trusting(caller))
		if err == nil {
			_, err = io.Copy(conn, io.LimitReader(conn, 5))
			err = errors.Join(err, conn.Close())
		}
		accepted <- err
	}()
	conn, err := caller.Call(t.Context(), address, answerer.Identity.PublicKey())
	testcheck.NoError(t, err)
	defer conn.Close()
	_, err = io.WriteString(conn, "hello")
	testcheck.NoError(t, err)
	if echo, err := io.ReadAll(conn); err != nil || string(echo) != "hello" {
		t.Fatalf("expected the echo, got %q (err %v)", echo, err)
	}
	testcheck.NoError(t, <-accepted)
}

func TestAnUnknownCallerIsRefused(t *testing.T) {
	caller, answerer, paired := newLink(t, 1), newLink(t, 2), newLink(t, 3)
	listener, address := listening(t, answerer)
	refused := make(chan error, 1)
	go func() {
		_, err := listener.Accept(t.Context(), trusting(paired))
		refused <- err
	}()
	if _, err := caller.Call(t.Context(), address, answerer.Identity.PublicKey()); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("expected the caller told it is not paired, got %v", err)
	}
	var refusal RefusedError
	if err := <-refused; !errors.As(err, &refusal) || !errors.Is(err, ErrNotPaired) {
		t.Fatalf("expected a refusal, got %v", err)
	}
}

// Ending `cade sync lan listen` right then said the caller was no cade: the
// handshake reports the cancellation in place of why it failed.
func TestARefusalIsStillOneWhenTheListenerIsEnding(t *testing.T) {
	caller, answerer := newLink(t, 1), newLink(t, 2)
	listener, address := listening(t, answerer)
	ctx, end := context.WithCancel(t.Context())
	defer end()
	go func() { _, _ = caller.Call(t.Context(), address, answerer.Identity.PublicKey()) }()
	_, err := listener.Accept(ctx, func([]byte) bool {
		end()
		time.Sleep(20 * time.Millisecond) // lets the handshake see the end first
		return false
	})
	if !errors.Is(err, ErrNotPaired) {
		t.Fatalf("expected the caller refused as not paired, got %v", err)
	}
}

func TestSomeoneElseAtTheAddressIsRefused(t *testing.T) {
	caller, impostor, paired := newLink(t, 1), newLink(t, 2), newLink(t, 3)
	listener, address := listening(t, impostor)
	go func() {
		for range 2 {
			_, _ = listener.Accept(t.Context(), anyone)
		}
	}()
	if _, err := caller.Call(t.Context(), address, paired.Identity.PublicKey()); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("expected another key refused, got %v", err)
	}
	if _, err := caller.Call(t.Context(), address, nil); err == nil {
		t.Fatal("expected a computer without a key refused")
	}
}

func TestPairingWithTheCode(t *testing.T) {
	caller, answerer := newLink(t, 1), newLink(t, 2)
	listener, address := listening(t, answerer)
	code, err := NewCode(rand.Reader)
	testcheck.NoError(t, err)
	type answer struct {
		peer Peer
		err  error
	}
	answered := make(chan answer, 1)
	go func() {
		peer, err := listener.AwaitPair(t.Context(), code, notebook)
		answered <- answer{peer, err}
	}()
	typed, err := ParseCode(code.String())
	testcheck.NoError(t, err)
	seen, err := caller.Pair(t.Context(), address, typed, desktop)
	other := <-answered
	if err != nil || other.err != nil || seen.Computer != notebook || other.peer.Computer != desktop {
		t.Fatalf("expected both to know the other, got %+v and %+v (%v, %v)", seen, other.peer, err, other.err)
	}
	if !bytes.Equal(seen.PublicKey, answerer.Identity.PublicKey()) || !bytes.Equal(other.peer.PublicKey, caller.Identity.PublicKey()) || !other.peer.Address.IsLoopback() {
		t.Fatal("expected each to keep the other's key and address")
	}
}

func TestPairingWithAnotherCodeFailsOnBothSides(t *testing.T) {
	caller, answerer := newLink(t, 1), newLink(t, 2)
	listener, address := listening(t, answerer)
	answered := make(chan error, 1)
	go func() {
		_, err := listener.AwaitPair(t.Context(), bytes.Repeat([]byte{1}, codeSize), notebook)
		answered <- err
	}()
	_, err := caller.Pair(t.Context(), address, bytes.Repeat([]byte{2}, codeSize), desktop)
	if other := <-answered; !errors.Is(err, ErrWrongCode) || !errors.Is(other, ErrWrongCode) {
		t.Fatalf("expected both to refuse, got %v and %v", err, other)
	}
}

// Someone in between has one connection with each side and passes on what each
// says: the proofs are of two different connections.
func TestPairingThroughSomeoneInBetweenFails(t *testing.T) {
	caller, middle, answerer := newLink(t, 1), newLink(t, 2), newLink(t, 3)
	listener, realAddress := listening(t, answerer)
	fake, fakeAddress := listening(t, middle)
	code := Code(bytes.Repeat([]byte{1}, codeSize))
	go func() {
		victim, err := fake.Accept(t.Context(), anyone)
		if err != nil {
			return
		}
		onward, err := middle.dial(t.Context(), realAddress, anyone)
		if err != nil {
			return
		}
		go func() { _, _ = io.Copy(onward, victim) }()
		_, _ = io.Copy(victim, onward)
		victim.Close()
	}()
	answered := make(chan error, 1)
	go func() {
		_, err := listener.AwaitPair(t.Context(), code, notebook)
		answered <- err
	}()
	_, err := caller.Pair(t.Context(), fakeAddress, code, desktop)
	if other := <-answered; !errors.Is(err, ErrWrongCode) || !errors.Is(other, ErrWrongCode) {
		t.Fatalf("expected the relay noticed on both sides, got %v and %v", err, other)
	}
}

func TestCodesAreTypedLoosely(t *testing.T) {
	code := Code(bytes.Repeat([]byte{0xA5}, codeSize))
	if got, err := ParseCode(" " + string(bytes.ToLower([]byte(code.String())))); err != nil || !bytes.Equal(got, code) {
		t.Fatalf("expected %v, got %v (err %v)", code, got, err)
	}
	for _, text := range []string{"", "ABCD", "0189-0189-0189-0189", code.String() + "A"} {
		if _, err := ParseCode(text); !errors.Is(err, ErrBadCode) {
			t.Errorf("expected %q refused, got %v", text, err)
		}
	}
}

func TestOnlyLocalAddressesAreCalled(t *testing.T) {
	for _, text := range []string{"192.168.0.10", "10.1.2.3:9", "127.0.0.1", "fd00::1", "[fd00::1]:9", "169.254.1.1"} {
		if address, err := ParseAddress(text); err != nil || address.Port() == 0 {
			t.Errorf("expected %q accepted, got %v (err %v)", text, address, err)
		}
	}
	for _, text := range []string{"8.8.8.8", "2001:4860:4860::8888", "[2001:4860:4860::8888]:9"} {
		if _, err := ParseAddress(text); !errors.Is(err, ErrPublicAddress) {
			t.Errorf("expected %q refused, got %v", text, err)
		}
	}
	if _, err := ParseAddress("notebook.example"); err == nil {
		t.Error("expected a name refused, not looked up")
	}
	if _, err := newLink(t, 1).Call(t.Context(), netip.MustParseAddrPort("8.8.8.8:1"), nil); !errors.Is(err, ErrPublicAddress) {
		t.Errorf("expected no call to a public address, got %v", err)
	}
}

// FakePublicConn comes from the internet.
type FakePublicConn struct {
	net.Conn
	closed sync.Once
	Closed chan struct{}
}

func (*FakePublicConn) RemoteAddr() net.Addr {
	return net.TCPAddrFromAddrPort(netip.MustParseAddrPort("8.8.8.8:1"))
}

func (c *FakePublicConn) Close() error {
	c.closed.Do(func() { close(c.Closed) })
	return nil
}

func TestACallerFromTheInternetHearsNothing(t *testing.T) {
	listener := &Listener{link: newLink(t, 1)}
	conn := &FakePublicConn{Closed: make(chan struct{})}
	if _, err := listener.letIn(t.Context(), conn, anyone); !errors.Is(err, ErrPublicAddress) {
		t.Fatalf("expected it refused before any byte, got %v", err)
	}
	<-conn.Closed
}

func TestCancellingStopsAWaitingListener(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	listener, err := newLink(t, 1).Listen(ctx, 0)
	testcheck.NoError(t, err)
	time.AfterFunc(10*time.Millisecond, cancel)
	if _, err := listener.Accept(ctx, anyone); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected the wait cancelled, got %v", err)
	}
}

func TestPlacesAreOnTheLocalNetwork(t *testing.T) {
	listener, address := listening(t, newLink(t, 1))
	places, err := listener.Places()
	testcheck.NoError(t, err)
	for _, place := range places {
		if parsed, err := ParseAddress(place); err != nil || parsed.Port() != address.Port() || parsed.Addr().IsLoopback() {
			t.Errorf("expected a place another computer can call, got %q (err %v)", place, err)
		}
	}
}

func TestASeedOfTheWrongSizeIsRefused(t *testing.T) {
	if _, err := NewIdentity([]byte("short")); err == nil {
		t.Fatal("expected a short seed refused")
	}
}
