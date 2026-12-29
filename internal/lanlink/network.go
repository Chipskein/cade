package lanlink

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// DefaultPort is where `cade sync lan listen` answers.
const DefaultPort = 47124

// ErrPublicAddress means an address outside the local network.
var ErrPublicAddress = errors.New("not an address of the local network")

// Network opens connections; SystemNetwork is the real one.
type Network interface {
	Dial(ctx context.Context, address netip.AddrPort) (net.Conn, error)
	Listen(ctx context.Context, port int) (net.Listener, error)
	// Addresses are the ones of this computer.
	Addresses() ([]netip.Addr, error)
}

// SystemNetwork is the network of the system.
type SystemNetwork struct{}

func (SystemNetwork) Dial(ctx context.Context, address netip.AddrPort) (net.Conn, error) {
	return new(net.Dialer).DialContext(ctx, "tcp", address.String())
}

func (SystemNetwork) Listen(ctx context.Context, port int) (net.Listener, error) {
	return new(net.ListenConfig).Listen(ctx, "tcp", ":"+strconv.Itoa(port))
}

func (SystemNetwork) Addresses() ([]netip.Addr, error) {
	found, err := net.InterfaceAddrs()
	if err != nil {
		return nil, fmt.Errorf("list the addresses of this computer: %w", err)
	}
	var addresses []netip.Addr
	for _, address := range found {
		if prefix, err := netip.ParsePrefix(address.String()); err == nil {
			addresses = append(addresses, prefix.Addr())
		}
	}
	return addresses, nil
}

// ParseAddress reads "192.168.0.10" or "192.168.0.10:47124". Names are not
// resolved: asking for one would tell the network what the user is doing.
//
//	address, err := lanlink.ParseAddress("192.168.0.10")
func ParseAddress(text string) (netip.AddrPort, error) {
	address, err := netip.ParseAddrPort(text)
	if err != nil {
		host, hostErr := netip.ParseAddr(strings.Trim(text, "[]"))
		if hostErr != nil {
			return netip.AddrPort{}, fmt.Errorf("address %q, expected an IP such as 192.168.0.10, or 192.168.0.10:%d: %w", text, DefaultPort, hostErr)
		}
		address = netip.AddrPortFrom(host, DefaultPort)
	}
	if !isLocal(address.Addr()) {
		return netip.AddrPort{}, fmt.Errorf("%w: %s", ErrPublicAddress, address.Addr())
	}
	return address, nil
}

// isLocal reports an address that routers do not take to the internet.
func isLocal(address netip.Addr) bool {
	address = address.Unmap()
	return address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast()
}

// remoteAddress is where conn comes from, refused when not local.
func remoteAddress(conn net.Conn) (netip.Addr, error) {
	remote, err := netip.ParseAddrPort(conn.RemoteAddr().String())
	if err != nil {
		return netip.Addr{}, fmt.Errorf("read the address of the other computer: %w", err)
	}
	if !isLocal(remote.Addr()) {
		return netip.Addr{}, fmt.Errorf("%w: %s", ErrPublicAddress, remote.Addr())
	}
	return remote.Addr().Unmap(), nil
}
