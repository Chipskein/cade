//go:build !unix && !windows

package localsocket

// Listen has no local socket to offer here.
func (e PathEndpoint) Listen() (Listener, error) { return nil, ErrUnsupported }

// Dial has no local socket to offer here.
func (e PathEndpoint) Dial() (Conn, error) { return nil, ErrUnsupported }
