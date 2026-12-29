package lanlink

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"time"
)

// introductionLimit bounds everything before the sync itself, so a computer
// that connects and says nothing does not hold the others.
const introductionLimit = 10 * time.Second

// welcome is what the answering side writes once it accepted the caller, who
// in TLS 1.3 finishes its part before knowing.
const welcome = byte(1)

// Link is this computer on the local network.
type Link struct {
	Network  Network
	Identity Identity
}

// Conn is a connection with a computer whose key is known.
type Conn struct {
	*tls.Conn
	// PublicKey is the other side's.
	PublicKey []byte
	from      netip.Addr
	release   func() bool
}

// Close ends the connection, telling the other side.
func (c *Conn) Close() error {
	c.release()
	return c.Conn.Close()
}

// Read reports a connection that fell as io.ErrUnexpectedEOF, however the
// system puts it.
func (c *Conn) Read(received []byte) (int, error) {
	count, err := c.Conn.Read(received)
	return count, asLost(err)
}

func (c *Conn) Write(sent []byte) (int, error) {
	count, err := c.Conn.Write(sent)
	return count, asLost(err)
}

func asLost(err error) error {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return err
	}
	return fmt.Errorf("%w: %w", io.ErrUnexpectedEOF, err)
}

// LastWord ends this side and waits for the other to hang up: closing with
// something unread would throw away what was just written.
func (c *Conn) LastWord() error {
	if err := errors.Join(c.CloseWrite(), c.SetReadDeadline(time.Now().Add(introductionLimit))); err != nil {
		return err
	}
	_, err := io.Copy(io.Discard, c)
	return err
}

// Call connects to the paired computer whose key is public.
//
//	conn, err := link.Call(ctx, address, computer.PublicKey)
func (l Link) Call(ctx context.Context, address netip.AddrPort, public []byte) (*Conn, error) {
	return l.dial(ctx, address, func(other []byte) bool { return len(public) > 0 && string(other) == string(public) })
}

func (l Link) dial(ctx context.Context, address netip.AddrPort, trusted func([]byte) bool) (*Conn, error) {
	if !isLocal(address.Addr()) {
		return nil, fmt.Errorf("%w: %s", ErrPublicAddress, address.Addr())
	}
	dialing, stop := context.WithTimeout(ctx, introductionLimit)
	defer stop()
	plain, err := l.Network.Dial(dialing, address)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", address, err)
	}
	conn, err := introduce(ctx, tls.Client(plain, l.Identity.tlsConfig(trusted)), address.Addr())
	if err != nil {
		return nil, err
	}
	if err := conn.awaitWelcome(); err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	return conn, nil
}

// awaitWelcome fails when the other side hangs up on a key it does not know.
func (c *Conn) awaitWelcome() error {
	if err := c.SetDeadline(time.Now().Add(introductionLimit)); err != nil {
		return err
	}
	answer := make([]byte, 1)
	if _, err := io.ReadFull(c, answer); err != nil || answer[0] != welcome {
		return fmt.Errorf("%w (%w)", ErrNotPaired, errors.Join(err))
	}
	return c.SetDeadline(time.Time{})
}

// introduce completes the TLS handshake; cancelling ctx closes the connection
// at any time after it.
func introduce(ctx context.Context, secure *tls.Conn, from netip.Addr) (*Conn, error) {
	shaking, stop := context.WithTimeout(ctx, introductionLimit)
	defer stop()
	if err := secure.HandshakeContext(shaking); err != nil {
		return nil, errors.Join(fmt.Errorf("greet %s: %w", from, err), secure.NetConn().Close())
	}
	public, err := publicKeyOf(secure.ConnectionState())
	if err != nil {
		return nil, errors.Join(err, secure.Close())
	}
	release := context.AfterFunc(ctx, func() { _ = secure.NetConn().Close() })
	return &Conn{Conn: secure, PublicKey: public, from: from, release: release}, nil
}

// Listener waits for the other computers.
type Listener struct {
	link  Link
	inner net.Listener
}

// Listen answers on port until ctx ends or Close.
func (l Link) Listen(ctx context.Context, port int) (*Listener, error) {
	inner, err := l.Network.Listen(ctx, port)
	if err != nil {
		return nil, fmt.Errorf("listen on port %d: %w", port, err)
	}
	context.AfterFunc(ctx, func() { _ = inner.Close() })
	return &Listener{link: l, inner: inner}, nil
}

// Close stops listening.
func (l *Listener) Close() error { return l.inner.Close() }

// Places are the addresses another computer can call.
func (l *Listener) Places() ([]string, error) {
	addresses, err := l.link.Network.Addresses()
	if err != nil {
		return nil, err
	}
	bound, err := netip.ParseAddrPort(l.inner.Addr().String())
	if err != nil {
		return nil, fmt.Errorf("read the port listened on: %w", err)
	}
	var places []string
	for _, address := range addresses {
		if address.Unmap().IsPrivate() {
			places = append(places, netip.AddrPortFrom(address.Unmap(), bound.Port()).String())
		}
	}
	return places, nil
}

// RefusedError is a computer that was not let in; listening goes on.
type RefusedError struct {
	From   string
	Reason error
}

func (e RefusedError) Error() string { return fmt.Sprintf("refused %s: %v", e.From, e.Reason) }

func (e RefusedError) Unwrap() error { return e.Reason }

// Accept waits for a computer whose key passes trusted.
//
//	conn, err := listener.Accept(ctx, func(public []byte) bool { return paired[string(public)] })
func (l *Listener) Accept(ctx context.Context, trusted func(public []byte) bool) (*Conn, error) {
	plain, err := l.inner.Accept()
	if err != nil {
		return nil, errors.Join(ctx.Err(), fmt.Errorf("wait for another computer: %w", err))
	}
	conn, err := l.letIn(ctx, plain, trusted)
	if err != nil {
		return nil, RefusedError{From: plain.RemoteAddr().String(), Reason: err}
	}
	return conn, nil
}

func (l *Listener) letIn(ctx context.Context, plain net.Conn, trusted func([]byte) bool) (*Conn, error) {
	from, err := remoteAddress(plain)
	if err != nil {
		return nil, errors.Join(err, plain.Close())
	}
	conn, err := l.recognize(ctx, plain, from, trusted)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Write([]byte{welcome}); err != nil {
		return nil, errors.Join(fmt.Errorf("welcome %s: %w", from, err), conn.Close())
	}
	return conn, nil
}

// recognize is introduce for a caller, who must pass trusted. A handshake
// cancelled meanwhile reports only that, so the verdict is kept apart.
func (l *Listener) recognize(ctx context.Context, plain net.Conn, from netip.Addr, trusted func([]byte) bool) (*Conn, error) {
	var stranger bool
	judge := func(public []byte) bool {
		stranger = !trusted(public)
		return !stranger
	}
	conn, err := introduce(ctx, tls.Server(plain, l.link.Identity.tlsConfig(judge)), from)
	if stranger {
		return nil, errors.Join(ErrNotPaired, err)
	}
	return conn, err
}
