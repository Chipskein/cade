// Package lanlink connects two of the user's computers on the local network
// (#124). It is the only package of cade that opens a network connection, and
// only `cade sync lan` uses it: PRIVACY promises so, and a test checks what the
// binary links.
package lanlink

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"math/big"
	"time"
)

// SeedSize is the length of the secret an Identity is made from.
const SeedSize = ed25519.SeedSize

// Identity is how the other computers know this one: by a key, since an
// address or a name can be anyone's.
type Identity struct {
	certificate tls.Certificate
	public      ed25519.PublicKey
}

// NewIdentity makes the identity of a seed kept in the database.
//
//	identity, err := lanlink.NewIdentity(seed)
func NewIdentity(seed []byte) (Identity, error) {
	if len(seed) != SeedSize {
		return Identity{}, fmt.Errorf("the seed of the network identity has %d bytes, expected %d", len(seed), SeedSize)
	}
	private := ed25519.NewKeyFromSeed(seed)
	public := private.Public().(ed25519.PublicKey)
	// TLS wants a certificate; nothing in it is read but the key.
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Unix(0, 0).AddDate(100, 0, 0)}
	encoded, err := x509.CreateCertificate(rand.Reader, template, template, public, private)
	if err != nil {
		return Identity{}, fmt.Errorf("make the certificate of the network identity: %w", err)
	}
	return Identity{certificate: tls.Certificate{Certificate: [][]byte{encoded}, PrivateKey: private}, public: public}, nil
}

// PublicKey is what the other computer keeps after pairing.
func (i Identity) PublicKey() []byte { return bytes.Clone(i.public) }

// ErrNotPaired means the key of the other side is not one the user paired.
var ErrNotPaired = errors.New("the other computer is not paired with this one")

// tlsConfig accepts only a side whose key passes trusted. The usual checks are
// off because there is no authority to ask: the key itself is compared.
func (i Identity) tlsConfig(trusted func(public []byte) bool) *tls.Config {
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{i.certificate},
		ClientAuth:             tls.RequireAnyClientCert,
		InsecureSkipVerify:     true, // #nosec G402 -- VerifyConnection below pins the key
		SessionTicketsDisabled: true,
		VerifyConnection: func(state tls.ConnectionState) error {
			public, err := publicKeyOf(state)
			if err != nil {
				return err
			}
			if !trusted(public) {
				return ErrNotPaired
			}
			return nil
		},
	}
}

func publicKeyOf(state tls.ConnectionState) ([]byte, error) {
	if len(state.PeerCertificates) != 1 {
		return nil, fmt.Errorf("the other computer sent %d certificates, expected 1", len(state.PeerCertificates))
	}
	public, isEd25519 := state.PeerCertificates[0].PublicKey.(ed25519.PublicKey)
	if !isEd25519 {
		return nil, fmt.Errorf("the other computer has a %T key, expected ed25519", state.PeerCertificates[0].PublicKey)
	}
	return public, nil
}

func anyone([]byte) bool { return true }
