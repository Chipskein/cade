package lanlink

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"time"

	"github.com/chipskein/cade/internal/event"
)

// PairingLimit is how long a code is good for.
const PairingLimit = 5 * time.Minute

// A code has 80 bits: whoever stands in between sees a proof made with it, and
// must not find it by trying, neither in PairingLimit nor later.
const (
	codeSize      = 10
	codeGroupSize = 4
)

var codeEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

var (
	// ErrBadCode means what was typed cannot be a code.
	ErrBadCode = errors.New("invalid pairing code")
	// ErrWrongCode means the two sides have different codes, or someone is in
	// between.
	ErrWrongCode = errors.New("the pairing codes differ")
)

// Code is the secret the user carries from one screen to the other, once.
type Code []byte

// NewCode draws a code from random (crypto/rand.Reader).
func NewCode(random io.Reader) (Code, error) {
	code := make(Code, codeSize)
	if _, err := io.ReadFull(random, code); err != nil {
		return nil, fmt.Errorf("draw a pairing code: %w", err)
	}
	return code, nil
}

// String writes the code in groups, "ABCD-EFGH-IJKL-MNOP".
func (c Code) String() string {
	encoded := codeEncoding.EncodeToString(c)
	var groups []string
	for start := 0; start < len(encoded); start += codeGroupSize {
		groups = append(groups, encoded[start:min(start+codeGroupSize, len(encoded))])
	}
	return strings.Join(groups, "-")
}

// ParseCode reads what String wrote, ignoring case, spaces and dashes.
func ParseCode(text string) (Code, error) {
	compact := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(text))
	code, err := codeEncoding.DecodeString(compact)
	if err != nil || len(compact) != codeEncoding.EncodedLen(codeSize) {
		return nil, fmt.Errorf("%w: %d characters, expected %d of A-Z and 2-7", ErrBadCode, len(compact), codeEncoding.EncodedLen(codeSize))
	}
	return code, nil
}

// Peer is a computer just paired.
type Peer struct {
	event.Computer
	PublicKey []byte
	// Address is where it was during the pairing.
	Address netip.Addr
}

// side tells apart the two proofs of one pairing, so neither can be sent back
// to who made it.
type side string

const (
	callingSide   side = "calling"
	answeringSide side = "answering"
)

// exporterLabel separates this use of the connection's secrets from any other.
const exporterLabel = "EXPORTER-cade-sync-pairing"

const proofSize = sha256.Size

// maxCard bounds the introduction of a computer not known yet.
const maxCard = 4 << 10

// card is what one side says of itself. Proof shows that it has the code and
// that both have the same connection: someone in between has two.
type card struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Proof []byte `json:"proof"`
}

func (c *Conn) proof(code Code, by side) ([]byte, error) {
	state := c.ConnectionState()
	bound, err := state.ExportKeyingMaterial(exporterLabel, []byte(by), proofSize)
	if err != nil {
		return nil, fmt.Errorf("bind the pairing to the connection: %w", err)
	}
	mac := hmac.New(sha256.New, code)
	mac.Write(bound)
	return mac.Sum(nil), nil
}

// Pair calls the computer at address, which shows code; self is what it will
// know this one by.
func (l Link) Pair(ctx context.Context, address netip.AddrPort, code Code, self event.Computer) (Peer, error) {
	conn, err := l.dial(ctx, address, anyone)
	if err != nil {
		return Peer{}, err
	}
	defer conn.Close()
	return conn.pair(code, self, callingSide, answeringSide)
}

// AwaitPair waits for a computer that knows code. One that does not is a
// RefusedError, after which the wait can go on.
func (l *Listener) AwaitPair(ctx context.Context, code Code, self event.Computer) (Peer, error) {
	conn, err := l.Accept(ctx, anyone)
	if err != nil {
		return Peer{}, err
	}
	defer conn.Close()
	peer, err := conn.pair(code, self, answeringSide, callingSide)
	if err != nil {
		return Peer{}, RefusedError{From: conn.from.String(), Reason: err}
	}
	return peer, nil
}

// pair exchanges the cards. The answering side shows its proof only after
// checking the caller's.
func (c *Conn) pair(code Code, self event.Computer, mine, theirs side) (Peer, error) {
	if err := c.SetDeadline(time.Now().Add(introductionLimit)); err != nil {
		return Peer{}, err
	}
	if mine == callingSide {
		if err := c.sendCard(code, self, mine); err != nil {
			return Peer{}, err
		}
		return c.receiveCard(code, theirs)
	}
	peer, err := c.receiveCard(code, theirs)
	if err != nil {
		return Peer{}, err
	}
	return peer, c.sendCard(code, self, mine)
}

func (c *Conn) sendCard(code Code, self event.Computer, by side) error {
	proof, err := c.proof(code, by)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(c).Encode(card{ID: self.ID, Name: self.Name, Proof: proof}); err != nil {
		return fmt.Errorf("introduce this computer: %w", err)
	}
	return nil
}

func (c *Conn) receiveCard(code Code, by side) (Peer, error) {
	var received card
	if err := json.NewDecoder(io.LimitReader(c, maxCard)).Decode(&received); err != nil {
		// The answering side hangs up on a wrong proof, without a word.
		return Peer{}, fmt.Errorf("%w (%w)", ErrWrongCode, err)
	}
	expected, err := c.proof(code, by)
	if err != nil {
		return Peer{}, err
	}
	if !hmac.Equal(received.Proof, expected) {
		return Peer{}, ErrWrongCode
	}
	if received.ID == "" {
		return Peer{}, errors.New("the other computer did not say its installation id")
	}
	return Peer{Computer: event.Computer{ID: received.ID, Name: received.Name}, PublicKey: c.PublicKey, Address: c.from}, nil
}
